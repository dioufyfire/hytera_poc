package server

import (
	"context"
	"encoding/json"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"github.com/dioufyfire/hytera_poc/server/internal/hub"
	"github.com/dioufyfire/hytera_poc/server/internal/proto"
	"github.com/dioufyfire/hytera_poc/server/internal/stats"
)

const (
	queueSize = 64
	// Les radios envoient un hello UDP toutes les 15 s. Au-delà de ce délai,
	// la voix repasse par la WebSocket.
	udpFresh = 40 * time.Second
)

// outgoing est un message en attente sur la WebSocket.
type outgoing struct {
	kind websocket.MessageType
	data []byte
	last bool // fermer après l'envoi

	group uint16 // voix de ce groupe, pour les statistiques
}

// conn est la liaison d'une radio. Il implémente hub.Peer sans jamais bloquer.
type conn struct {
	session *hub.Session
	stats   *stats.Counter // nil pour une console : elle n'utilise pas de carte SIM
	udp     *net.UDPConn
	cipher  *proto.Cipher
	out     chan outgoing
	cancel  context.CancelFunc

	mu       sync.Mutex
	addr     netip.AddrPort // adresse UDP vérifiée
	seen     time.Time
	replay   proto.Replay
	counter  uint64
	uplink   uplink
	locating bool // dernière consigne de localisation envoyée à la radio
	nearby   bool // de même pour les Wi-Fi et antennes, sans GPS

	lastHeard atomic.Int64 // dernière nouvelle de la radio, en UnixNano
}

// alive note un signe de vie de la radio : message, voix ou ping.
func (c *conn) alive() { c.lastHeard.Store(time.Now().UnixNano()) }

// watch coupe la liaison quand la radio ne donne plus de nouvelles pendant silence.
func (c *conn) watch(ctx context.Context, silence time.Duration) {
	check := time.NewTicker(silence / 6)
	defer check.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-check.C:
			if time.Since(time.Unix(0, c.lastHeard.Load())) > silence {
				return
			}
		}
	}
}

// count ajoute des octets aux statistiques de la radio.
func (c *conn) count(group uint16, up, down int) {
	if c != nil && c.stats != nil {
		c.stats.Data(c.session.Device, group, up, down)
	}
}

var _ hub.Peer = (*conn)(nil)

func (c *conn) Control(m proto.Message) { c.control(m, false) }

func (c *conn) control(m proto.Message, last bool) {
	data, err := json.Marshal(m)
	if err != nil {
		panic(err) // impossible : Message ne contient que des types simples
	}
	c.enqueue(outgoing{kind: websocket.MessageText, data: data, last: last})
}

func (c *conn) Voice(f proto.Frame) {
	c.mu.Lock()
	addr, fresh := c.addr, time.Since(c.seen) < udpFresh
	c.mu.Unlock()
	if fresh {
		c.sendUDP(addr, f)
		return
	}
	c.enqueue(outgoing{kind: websocket.MessageBinary, data: f.Encode(), group: f.Group})
}

// heard note l'arrivée d'une trame de voix de la radio.
func (c *conn) heard(f proto.Frame, udp bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.uplink.frame(f.Seq, udp, time.Now())
}

func (c *conn) Close(code string) {
	c.control(proto.Message{Type: proto.TypeError, Code: code}, true)
}

// enqueue coupe la liaison si la radio ne suit plus : elle se reconnectera.
func (c *conn) enqueue(o outgoing) {
	select {
	case c.out <- o:
	default:
		c.cancel()
	}
}

func (c *conn) sendUDP(to netip.AddrPort, f proto.Frame) {
	c.mu.Lock()
	c.counter++
	counter := c.counter
	c.mu.Unlock()
	// Une erreur d'envoi équivaut à un paquet perdu.
	packet := c.cipher.Seal(proto.ToDevice, c.session.ID, counter, f.Encode())
	c.udp.WriteToUDPAddrPort(packet, to)
	c.count(f.Group, 0, len(packet)+stats.UDPOverhead)
}

// openUDP vérifie un paquet et retient son adresse d'origine, qui peut changer (4G, Wi-Fi, NAT).
func (c *conn) openUDP(from netip.AddrPort, counter uint64, packet []byte) (proto.Frame, bool) {
	plain, err := c.cipher.Open(proto.ToServer, counter, packet)
	if err != nil {
		return proto.Frame{}, false
	}
	frame, err := proto.DecodeFrame(plain)
	if err != nil {
		return proto.Frame{}, false
	}
	c.alive()
	c.mu.Lock()
	defer c.mu.Unlock()
	ok, newest := c.replay.Accept(counter)
	if newest {
		c.addr, c.seen = from, time.Now()
	}
	return frame, ok
}

// writeLoop envoie les messages en attente, et un ping toutes les every (0 : jamais).
func (c *conn) writeLoop(ctx context.Context, ws *websocket.Conn, every time.Duration) {
	var pings <-chan time.Time
	if every > 0 {
		ping := time.NewTicker(every)
		defer ping.Stop()
		pings = ping.C
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-pings:
			pctx, cancel := context.WithTimeout(ctx, writeTimeout)
			err := ws.Ping(pctx)
			cancel()
			if err != nil {
				return
			}
			c.count(0, stats.WSOverhead+stats.WSAck, stats.WSOverhead+stats.WSAck)
		case o := <-c.out:
			wctx, cancel := context.WithTimeout(ctx, writeTimeout)
			err := ws.Write(wctx, o.kind, o.data)
			cancel()
			if err == nil {
				c.count(o.group, stats.WSAck, len(o.data)+stats.WSOverhead)
			}
			if err != nil || o.last {
				return
			}
		}
	}
}
