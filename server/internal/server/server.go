// Package server relie le hub au réseau : WebSocket pour le contrôle, UDP chiffré pour la voix.
package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/dioufyfire/hytera_poc/server/internal/alarm"
	"github.com/dioufyfire/hytera_poc/server/internal/battery"
	"github.com/dioufyfire/hytera_poc/server/internal/hub"
	"github.com/dioufyfire/hytera_poc/server/internal/message"
	"github.com/dioufyfire/hytera_poc/server/internal/position"
	"github.com/dioufyfire/hytera_poc/server/internal/proto"
	"github.com/dioufyfire/hytera_poc/server/internal/stats"
	"github.com/dioufyfire/hytera_poc/server/internal/store"
	"github.com/dioufyfire/hytera_poc/server/internal/update"
)

const (
	authTimeout  = 5 * time.Second
	writeTimeout = 10 * time.Second
	pingEvery    = 30 * time.Second // consoles seulement
	// Les radios donnent signe de vie elles-mêmes, au rythme qui leur convient le mieux : un ping du
	// serveur réveillerait leur 4G en plus de leurs propres envois. Sans nouvelles pendant
	// radioSilence, la radio est considérée comme partie.
	keepaliveEvery = 60 * time.Second
	radioSilence   = 3 * keepaliveEvery
	tickEvery      = 200 * time.Millisecond
	readLimit      = 4096
)

type Server struct {
	store   *store.Store
	hub     *hub.Hub
	alarm   *alarm.Center
	where   *position.Tracker
	power   *battery.Tracker
	texts   *message.Center
	stats   *stats.Counter
	updates *update.Center
	udp     *net.UDPConn
	port    int // port UDP annoncé aux radios
	log     *slog.Logger

	mu    sync.RWMutex
	conns map[uint32]*conn // par session
}

// New prépare le serveur. advertisedPort est le port UDP vu par les radios
// (0 : celui de udp), différent seulement derrière une redirection de port.
func New(st *store.Store, h *hub.Hub, alarms *alarm.Center, positions *position.Tracker, batteries *battery.Tracker, texts *message.Center, counts *stats.Counter, updates *update.Center, udp *net.UDPConn, advertisedPort int, log *slog.Logger) *Server {
	if advertisedPort == 0 {
		advertisedPort = udp.LocalAddr().(*net.UDPAddr).Port
	}
	return &Server{store: st, hub: h, alarm: alarms, where: positions, power: batteries, texts: texts, stats: counts, updates: updates, udp: udp, port: advertisedPort, log: log, conns: map[uint32]*conn{}}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/radio", s.radio)
	mux.HandleFunc("GET /v1/app", s.app)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok\n")) })
	return mux
}

// Run fait tourner la réception UDP et les délais de parole jusqu'à la fin de ctx.
func (s *Server) Run(ctx context.Context) {
	go func() {
		tick := time.NewTicker(tickEvery)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				s.udp.Close()
				return
			case <-tick.C:
				s.hub.Tick()
			}
		}
	}()
	buf := make([]byte, proto.MaxDatagram+1)
	for {
		n, from, err := s.udp.ReadFromUDPAddrPort(buf)
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			s.log.Warn("lecture UDP", "err", err)
			continue
		}
		s.datagram(from, buf[:n])
	}
}

func (s *Server) datagram(from netip.AddrPort, packet []byte) {
	id, counter, ok := proto.ParseHeader(packet)
	if !ok {
		return
	}
	s.mu.RLock()
	c := s.conns[id]
	s.mu.RUnlock()
	if c == nil {
		return
	}
	frame, ok := c.openUDP(from, counter, packet)
	if !ok {
		return
	}
	c.count(frame.Group, len(packet)+stats.UDPOverhead, 0) // groupe 0 pour un hello
	switch frame.Kind {
	case proto.KindHello:
		c.sendUDP(from, proto.Frame{Kind: proto.KindHello})
	case proto.KindVoice:
		c.heard(frame, true)
		s.hub.Voice(c.session, frame)
	}
}

// radio gère la WebSocket d'une radio, de l'authentification à la déconnexion.
func (s *Server) radio(w http.ResponseWriter, r *http.Request) {
	var c *conn
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		OnPingReceived: func(context.Context, []byte) bool { // versions de l'app jusqu'à 0.1.95
			c.alive()
			c.count(0, stats.WSOverhead+stats.WSAck, stats.WSOverhead+stats.WSAck)
			return true
		},
	})
	if err != nil {
		return // Accept a déjà répondu
	}
	defer ws.CloseNow()
	ws.SetReadLimit(readLimit)

	settings, auth, ok := s.authenticate(r.Context(), ws)
	if !ok {
		return
	}
	device := settings.Device
	key := make([]byte, proto.KeySize)
	rand.Read(key) // ne renvoie jamais d'erreur
	cipher, err := proto.NewCipher(key)
	if err != nil {
		s.log.Error("chiffrement", "err", err)
		return
	}

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	c = &conn{
		session: &hub.Session{
			Device: device.ID, Label: device.Label, Priority: device.Priority, Allowed: device.Groups,
		},
		stats: s.stats, udp: s.udp, cipher: cipher, out: make(chan outgoing, queueSize), cancel: cancel,
	}
	c.alive()
	groups := []proto.Group{}
	for _, g := range settings.Groups {
		groups = append(groups, proto.Group(g))
	}
	s.hub.Connect(c.session, c, func() {
		s.mu.Lock()
		s.conns[c.session.ID] = c
		s.mu.Unlock()
		c.Control(proto.Message{
			Type: proto.TypeWelcome, Session: c.session.ID, VoiceKey: key, UDPPort: s.port, Groups: groups,
			Locate: !device.NoLocation, Texts: s.store.Console().Texts, LoneWorker: device.LoneWorker,
			Update:    s.updates.Connected(device.ID, auth.Version, auth.VersionName),
			Keepalive: int(keepaliveEvery / time.Second),
		})
	})
	// Un administrateur a pu modifier la radio pendant la connexion.
	if now, ok := s.store.Settings(device.ID); !ok || now.Device.TokenHash != device.TokenHash {
		s.hub.Kick(device.ID, proto.ErrAuth)
	} else if !now.Equal(settings) {
		s.hub.Kick(device.ID, proto.ErrUpdated)
	}
	s.alarm.Connected(c.session)
	s.texts.Connected(c.session)
	log := s.log.With("radio", device.ID, "session", c.session.ID)
	c.count(0, stats.ConnectUp, stats.ConnectDown)
	log.Info("radio connectée", "nom", device.Label)
	start := time.Now()
	var reason error
	defer func() {
		s.hub.Disconnect(c.session)
		s.updates.Disconnected(device.ID)
		s.mu.Lock()
		delete(s.conns, c.session.ID)
		s.mu.Unlock()
		log.Info("radio déconnectée", "duree_s", int(time.Since(start).Seconds()), "raison", reason)
	}()

	go func() {
		defer cancel()
		c.writeLoop(ctx, ws, 0)
	}()
	go func() {
		defer cancel()
		c.watch(ctx, radioSilence)
	}()
	reason = s.readLoop(ctx, ws, c, log)
}

func (s *Server) authenticate(ctx context.Context, ws *websocket.Conn) (store.Settings, proto.Message, bool) {
	ctx, cancel := context.WithTimeout(ctx, authTimeout)
	defer cancel()
	var m proto.Message
	kind, data, err := ws.Read(ctx)
	if err != nil {
		return store.Settings{}, m, false
	}
	if kind == websocket.MessageText && json.Unmarshal(data, &m) == nil && m.Type == proto.TypeAuth {
		if settings, ok := s.store.Authenticate(m.Device, m.Token); ok {
			return settings, m, true
		}
	}
	s.log.Warn("authentification refusée", "radio", m.Device)
	data, _ = json.Marshal(proto.Message{Type: proto.TypeError, Code: proto.ErrAuth})
	ws.Write(ctx, websocket.MessageText, data)
	ws.Close(websocket.StatusPolicyViolation, proto.ErrAuth)
	return store.Settings{}, m, false
}

func (s *Server) readLoop(ctx context.Context, ws *websocket.Conn, c *conn, log *slog.Logger) error {
	for {
		kind, data, err := ws.Read(ctx)
		if err != nil {
			return err
		}
		c.alive()
		if kind == websocket.MessageBinary { // voix de repli, sans UDP
			if f, err := proto.DecodeFrame(data); err == nil && f.Kind == proto.KindVoice {
				c.count(f.Group, len(data)+stats.WSOverhead, stats.WSAck)
				c.heard(f, false)
				s.hub.Voice(c.session, f)
			}
			continue
		}
		c.count(0, len(data)+stats.WSOverhead, stats.WSAck)
		var m proto.Message
		if err := json.Unmarshal(data, &m); err != nil {
			m.Type = ""
		}
		switch m.Type {
		case proto.TypeKeepalive:
			c.Control(proto.Message{Type: proto.TypeKeepalive})
		case proto.TypeJoin:
			s.hub.Join(c.session, m.Group)
		case proto.TypeRequest:
			c.mu.Lock()
			c.uplink.report(log) // la précédente a pu être coupée sans être rendue
			c.uplink.ask(time.Now())
			c.mu.Unlock()
			s.hub.Request(c.session)
		case proto.TypeRelease:
			c.mu.Lock()
			c.uplink.report(log)
			c.mu.Unlock()
			s.hub.Release(c.session)
		case proto.TypeUpdateStatus:
			if m.Status != nil && len(m.Status.State) < 20 && len(m.Status.Reason) < 300 {
				s.updates.Report(c.session.Device, *m.Status)
			}
		case proto.TypeContacts:
			s.hub.Contacts(c.session)
		case proto.TypeCall:
			s.hub.Call(c.session, m.Session)
		case proto.TypeHangUp:
			s.hub.HangUp(c.session)
		case proto.TypeSOS:
			if m.Key == "" || len(m.Key) > 64 {
				c.Control(proto.Message{Type: proto.TypeError, Code: proto.ErrBadMessage})
				continue
			}
			reason := ""
			if m.Reason == proto.SOSLoneWorker {
				reason = m.Reason
			}
			s.alarm.Raise(c.session, m.Key, reason)
		case proto.TypeText:
			if m.Key == "" || len(m.Key) > 64 || m.Text == nil {
				c.Control(proto.Message{Type: proto.TypeError, Code: proto.ErrBadMessage})
				continue
			}
			s.texts.FromRadio(c.session, m.Key, *m.Text)
		case proto.TypeTextReceived, proto.TypeTextRead:
			status := message.Received
			if m.Type == proto.TypeTextRead {
				status = message.Read
			}
			if m.Text != nil {
				s.texts.Mark(c.session.Device, m.Text.ID, status)
			}
		case proto.TypePosition:
			now, ok := s.store.Settings(c.session.Device)
			if !ok || now.Device.NoLocation {
				continue // suivi coupé entre-temps
			}
			if m.Position == nil || !s.where.Set(c.session.Device, *m.Position) {
				c.Control(proto.Message{Type: proto.TypeError, Code: proto.ErrBadMessage})
			}
		case proto.TypeBattery:
			if m.Battery == nil || !s.power.Set(c.session.Device, *m.Battery) {
				c.Control(proto.Message{Type: proto.TypeError, Code: proto.ErrBadMessage})
			}
		default:
			c.Control(proto.Message{Type: proto.TypeError, Code: proto.ErrBadMessage})
		}
	}
}

// app envoie l'APK publié à une radio, avec son numéro de série et son jeton dans les en-têtes.
// Les demandes partielles (Range) permettent de reprendre un téléchargement coupé.
func (s *Server) app(w http.ResponseWriter, r *http.Request) {
	device := r.Header.Get("X-Device")
	token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if _, ok := s.store.Authenticate(device, token); !ok {
		http.Error(w, "radio inconnue", http.StatusUnauthorized)
		return
	}
	version, _ := strconv.Atoi(r.URL.Query().Get("version"))
	path, ok := s.updates.APK(device, version)
	if !ok {
		http.Error(w, "version non publiée", http.StatusNotFound)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		http.Error(w, "version non publiée", http.StatusNotFound)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		http.Error(w, "lecture impossible", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	http.ServeContent(w, r, "pocpro.apk", info.ModTime(), f)
	if r.Header.Get("Range") == "" || strings.HasPrefix(r.Header.Get("Range"), "bytes=0-") {
		s.log.Info("application téléchargée", "radio", device, "version", version)
	}
}
