package server_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/dioufyfire/hytera_poc/server/internal/alarm"
	"github.com/dioufyfire/hytera_poc/server/internal/battery"
	"github.com/dioufyfire/hytera_poc/server/internal/client"
	"github.com/dioufyfire/hytera_poc/server/internal/history"
	"github.com/dioufyfire/hytera_poc/server/internal/hub"
	"github.com/dioufyfire/hytera_poc/server/internal/message"
	"github.com/dioufyfire/hytera_poc/server/internal/nearby"
	"github.com/dioufyfire/hytera_poc/server/internal/position"
	"github.com/dioufyfire/hytera_poc/server/internal/proto"
	"github.com/dioufyfire/hytera_poc/server/internal/server"
	"github.com/dioufyfire/hytera_poc/server/internal/stats"
	"github.com/dioufyfire/hytera_poc/server/internal/store"
	"github.com/dioufyfire/hytera_poc/server/internal/update"
)

// bench démarre un vrai serveur (TLS et UDP) sur la machine locale.
type bench struct {
	t       *testing.T
	store   *store.Store
	server  *server.Server
	alarm   *alarm.Center
	where   *position.Tracker
	power   *battery.Tracker
	updates *update.Center
	stats   *stats.Counter
	http    *httptest.Server
}

func newBench(t *testing.T) *bench {
	path := filepath.Join(t.TempDir(), "ptt.json")
	if err := store.Create(path, "Général"); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	udp, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	h, log := hub.New(hub.DefaultLimits, time.Now), slog.New(slog.NewTextHandler(io.Discard, nil))
	alarms := alarm.New(st, h, log)
	positions := position.Open(filepath.Join(t.TempDir(), "positions.json"), log)
	messages := message.Open(filepath.Join(t.TempDir(), "messages.json"), st, h, log)
	batteries := battery.New()
	counts, err := stats.Open(filepath.Join(t.TempDir(), "stats"), log)
	if err != nil {
		t.Fatal(err)
	}
	past, err := history.Open(filepath.Join(t.TempDir(), "history"), filepath.Join(t.TempDir(), "history.key"), st, log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(past.Close)
	h.Record(counts, past)
	updates, err := update.Open(filepath.Join(t.TempDir(), "app"), h.Send, log)
	if err != nil {
		t.Fatal(err)
	}
	s := server.New(st, h, alarms, positions, batteries, messages, counts, updates, udp, 0, log)
	s.Archive(past)
	s.Nearby(nearby.Open(t.TempDir(), st, positions, func(context.Context, string, proto.Scan) (nearby.Fix, error) {
		return nearby.Fix{Lat: 14.6, Lon: -17.4, Accuracy: 40}, nil
	}, log, time.Now))
	ctx, cancel := context.WithCancel(context.Background())
	go s.Run(ctx)
	b := &bench{t, st, s, alarms, positions, batteries, updates, counts, httptest.NewTLSServer(s.Handler())}
	t.Cleanup(func() { cancel(); b.http.CloseClientConnections(); b.http.Close() })
	return b
}

type radio struct {
	*client.Client
	t       *testing.T
	control chan proto.Message
	sos     chan proto.Message
	voice   chan voice
}

type voice struct {
	proto.Frame
	udp bool
}

func (b *bench) options(id, token string) client.Options {
	roots := x509.NewCertPool()
	roots.AddCert(b.http.Certificate())
	return client.Options{
		URL: "wss" + strings.TrimPrefix(b.http.URL, "https") + "/v1/radio",
		TLS: &tls.Config{RootCAs: roots}, Device: id, Token: token,
	}
}

// radio enregistre une radio, la connecte et la place dans le groupe 1.
func (b *bench) radio(id string, priority int, udp bool) *radio {
	b.t.Helper()
	token, err := b.store.AddDevice(store.Device{ID: id, Label: "Radio " + id, Priority: priority, Groups: []uint16{1}})
	if err != nil {
		b.t.Fatal(err)
	}
	return b.connect(id, token, udp)
}

func (b *bench) connect(id, token string, udp bool) *radio {
	b.t.Helper()
	r := &radio{t: b.t, control: make(chan proto.Message, 100), sos: make(chan proto.Message, 100), voice: make(chan voice, 100)}
	opt := b.options(id, token)
	opt.NoUDP = !udp
	opt.OnControl = func(m proto.Message) {
		if m.Type == proto.TypeSOS { // peut arriver avant la fin de la connexion
			r.sos <- m
		} else {
			r.control <- m
		}
	}
	opt.OnVoice = func(f proto.Frame, udp bool) { r.voice <- voice{f, udp} }
	var err error
	if r.Client, err = client.Dial(context.Background(), opt); err != nil {
		b.t.Fatal(err)
	}
	b.t.Cleanup(r.Close)
	for deadline := time.Now().Add(3 * time.Second); udp && !r.UDPReady(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			b.t.Fatal("l'UDP ne s'établit pas")
		}
	}
	r.send(proto.Message{Type: proto.TypeJoin, Group: 1})
	r.wait(proto.TypeJoined)
	return r
}

func (r *radio) send(m proto.Message) {
	r.t.Helper()
	if err := r.Send(m); err != nil {
		r.t.Fatal(err)
	}
}

// wait attend un type de message en ignorant les autres.
func (r *radio) wait(kind string) proto.Message {
	r.t.Helper()
	var source chan proto.Message
	if kind == proto.TypeSOS {
		source = r.sos
	}
	timeout := time.After(3 * time.Second)
	for {
		select {
		case m := <-r.control:
			if m.Type == kind {
				return m
			}
		case m := <-source:
			return m
		case <-timeout:
			r.t.Fatalf("%s non reçu", kind)
		}
	}
}

func (r *radio) hear(text string, udp bool) {
	r.t.Helper()
	select {
	case v := <-r.voice:
		if string(v.Opus) != text || v.udp != udp {
			r.t.Fatalf("entendu %q (udp=%v), attendu %q (udp=%v)", v.Opus, v.udp, text, udp)
		}
	case <-time.After(3 * time.Second):
		r.t.Fatalf("voix %q non reçue", text)
	}
}

func TestVoixEntreRadiosUDPEtRepli(t *testing.T) {
	b := newBench(t)
	alice, bob, carol := b.radio("A", 0, true), b.radio("B", 0, true), b.radio("C", 0, false)

	alice.send(proto.Message{Type: proto.TypeRequest})
	alice.wait(proto.TypeGranted)
	if who := bob.wait(proto.TypeTaken).Speaker; who == nil || who.Label != "Radio A" {
		t.Fatalf("orateur annoncé : %+v", who)
	}
	if err := alice.Voice(1, 0, []byte("bonjour")); err != nil {
		t.Fatal(err)
	}
	bob.hear("bonjour", true)
	carol.hear("bonjour", false)
	alice.send(proto.Message{Type: proto.TypeRelease})
	carol.wait(proto.TypeIdle)

	carol.send(proto.Message{Type: proto.TypeRequest}) // sans UDP, dans l'autre sens
	carol.wait(proto.TypeGranted)
	if err := carol.Voice(1, 0, []byte("recu")); err != nil {
		t.Fatal(err)
	}
	alice.hear("recu", true)

	carol.send(proto.Message{Type: proto.TypeRelease})
	carol.wait(proto.TypeIdle)

	// Chaque radio est comptée dans le groupe : envoi pour qui parle, réception pour les autres.
	rows := map[string]stats.Row{}
	for _, r := range b.stats.Report(1, 1).Rows {
		rows[r.Device] = r
	}
	if a, c := rows["A"], rows["C"]; a.Talks != 1 || c.Talks != 1 || a.Up == 0 || a.Down == 0 || c.Up <= a.Up || rows["B"].Up != 0 || rows["B"].Down == 0 {
		t.Errorf("statistiques : %+v", rows)
	}
}

func TestMiseAJour(t *testing.T) {
	apk, err := os.ReadFile("../../../android/app/build/outputs/apk/debug/app-debug.apk")
	if err != nil {
		t.Skip("APK pas encore compilé")
	}
	b := newBench(t)
	token, err := b.store.AddDevice(store.Device{ID: "A", Label: "Radio A", Groups: []uint16{1}})
	if err != nil {
		t.Fatal(err)
	}
	opt := b.options("A", token)
	opt.Version = 0 // ancienne application
	updates := make(chan proto.Message, 10)
	opt.OnControl = func(m proto.Message) {
		if m.Type == proto.TypeUpdate {
			updates <- m
		}
	}
	a, err := client.Dial(context.Background(), opt)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if a.Welcome.Update != nil {
		t.Fatal("rien n'est encore publié")
	}
	rel, err := b.updates.Publish(apk, nil, "admin")
	if err != nil {
		t.Fatal(err)
	}
	select { // proposée tout de suite à la radio connectée
	case m := <-updates:
		if m.Update.Version != rel.Version || m.Update.SHA256 != rel.SHA256 {
			t.Errorf("proposition : %+v", m.Update)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("pas de proposition")
	}

	get := func(device, token string, version int, ranges string) *http.Response {
		r, _ := http.NewRequest("GET", b.http.URL+"/v1/app?version="+strconv.Itoa(version), nil)
		r.Header.Set("X-Device", device)
		r.Header.Set("Authorization", "Bearer "+token)
		if ranges != "" {
			r.Header.Set("Range", ranges)
		}
		res, err := b.http.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	res := get("A", token, rel.Version, "")
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || !bytes.Equal(body, apk) {
		t.Errorf("téléchargement : %d, %d octets", res.StatusCode, len(body))
	}
	if res := get("A", token, rel.Version, "bytes=100-"); res.StatusCode != 206 {
		t.Errorf("reprise : %d", res.StatusCode)
	}
	for _, c := range []struct {
		device, token string
		version       int
	}{{"A", "mauvais", rel.Version}, {"A", token, rel.Version + 1}, {"inconnue", token, rel.Version}} {
		if res := get(c.device, c.token, c.version, ""); res.StatusCode == 200 {
			t.Errorf("%+v accepté", c)
		}
	}

	// Une radio à jour ne reçoit rien ; une radio non visée non plus.
	opt.Version = rel.Version
	if a2, err := client.Dial(context.Background(), opt); err != nil || a2.Welcome.Update != nil {
		t.Errorf("radio à jour : %v %+v", err, a2.Welcome.Update)
	} else {
		a2.Close()
	}
	if _, err := b.updates.Publish(apk, []string{"B"}, "admin"); err != nil {
		t.Fatal(err)
	}
	opt.Version = 0
	if a3, err := client.Dial(context.Background(), opt); err != nil || a3.Welcome.Update != nil {
		t.Errorf("radio non visée : %v", err)
	} else {
		a3.Close()
	}
}

func TestPrioriteSurLeReseau(t *testing.T) {
	b := newBench(t)
	a, chief := b.radio("A", 0, false), b.radio("CHEF", 10, false)
	a.send(proto.Message{Type: proto.TypeRequest})
	a.wait(proto.TypeGranted)
	chief.send(proto.Message{Type: proto.TypeRequest})
	if m := a.wait(proto.TypeRevoked); m.Reason != proto.RevokedPriority {
		t.Errorf("raison : %s", m.Reason)
	}
	chief.wait(proto.TypeGranted)
}

func TestAccesRefuse(t *testing.T) {
	b := newBench(t)
	b.radio("A", 0, false)
	for _, c := range [][2]string{{"A", "faux"}, {"INCONNUE", "faux"}, {"", ""}} {
		if r, err := client.Dial(context.Background(), b.options(c[0], c[1])); err == nil {
			r.Close()
			t.Errorf("accès accordé à tort à %q", c[0])
		}
	}
	opt := b.options("A", "faux")
	opt.TLS = nil // certificat inconnu
	if _, err := client.Dial(context.Background(), opt); err == nil {
		t.Error("un certificat inconnu doit être refusé")
	}
}

func TestReconnexionFermeLAncienne(t *testing.T) {
	b := newBench(t)
	token, err := b.store.AddDevice(store.Device{ID: "A", Label: "A", Groups: []uint16{1}})
	if err != nil {
		t.Fatal(err)
	}
	old := b.connect("A", token, false)
	b.connect("A", token, false)
	if m := old.wait(proto.TypeError); m.Code != proto.ErrReplaced {
		t.Errorf("code : %s", m.Code)
	}
	select {
	case <-old.Done():
	case <-time.After(3 * time.Second):
		t.Error("l'ancienne liaison reste ouverte")
	}
}

func TestSOS(t *testing.T) {
	b := newBench(t)
	if _, err := b.store.AddGroup("Autre"); err != nil {
		t.Fatal(err)
	}
	connect := func(id string, groups ...uint16) *radio {
		token, err := b.store.AddDevice(store.Device{ID: id, Label: "Radio " + id, Groups: groups})
		if err != nil {
			t.Fatal(err)
		}
		return b.connect(id, token, false)
	}
	chief := b.radio("CHEF", 10, false)
	tokenA, err := b.store.AddDevice(store.Device{ID: "A", Label: "Radio A", Groups: []uint16{1}})
	if err != nil {
		t.Fatal(err)
	}
	a := b.connect("A", tokenA, false)
	elsewhere := connect("B", 1, 2)
	elsewhere.send(proto.Message{Type: proto.TypeJoin, Group: 2})
	elsewhere.wait(proto.TypeJoined)

	a.send(proto.Message{Type: proto.TypeSOS}) // sans clé
	if m := a.wait(proto.TypeError); m.Code != proto.ErrBadMessage {
		t.Errorf("code : %s", m.Code)
	}
	sos := proto.Message{Type: proto.TypeSOS, Key: "cle-1"}
	a.send(sos)
	id := a.wait(proto.TypeSOSReceived).Alarm.ID
	for _, r := range []*radio{chief, elsewhere} { // aussi celle qui écoute un autre groupe
		if m := r.wait(proto.TypeSOS); m.Alarm.Label != "Radio A" || m.Alarm.ID != id {
			t.Errorf("alerte : %+v", m.Alarm)
		}
	}
	a.send(sos) // renvoyée : pas de doublon
	if again := a.wait(proto.TypeSOSReceived).Alarm.ID; again != id || len(b.store.Alarms()) != 1 {
		t.Errorf("alerte doublée : %d puis %d", id, again)
	}

	// En détresse, la radio prend la parole au plus prioritaire, qui ne peut pas la reprendre.
	chief.send(proto.Message{Type: proto.TypeRequest})
	chief.wait(proto.TypeGranted)
	a.send(proto.Message{Type: proto.TypeRequest})
	a.wait(proto.TypeGranted)
	chief.wait(proto.TypeRevoked)
	chief.send(proto.Message{Type: proto.TypeRequest})
	chief.wait(proto.TypeDenied)

	late := connect("C", 1) // arrive après l'alerte
	late.wait(proto.TypeSOS)

	a.Close()
	<-a.Done()
	if err := b.alarm.Ack(id, "admin"); err != nil {
		t.Fatal(err)
	}
	if m := late.wait(proto.TypeSOSCleared); m.By != "admin" || m.Alarm.ID != id {
		t.Errorf("prise en charge : %+v", m)
	}
	a = b.connect("A", tokenA, false) // absente pendant la prise en charge, elle redemande
	a.send(sos)
	if m := a.wait(proto.TypeSOSCleared); m.Key != sos.Key {
		t.Errorf("clé : %q", m.Key)
	}
	a.send(proto.Message{Type: proto.TypeSOS, Key: "cle-2"})
	if next := a.wait(proto.TypeSOSReceived).Alarm.ID; next == id {
		t.Error("un nouvel appui doit créer une nouvelle alerte")
	}
}

func TestPosition(t *testing.T) {
	b := newBench(t)
	d := store.Device{ID: "A", Label: "A", Groups: []uint16{1}}
	token, err := b.store.AddDevice(d)
	if err != nil {
		t.Fatal(err)
	}
	a := b.connect("A", token, false)
	a.send(proto.Message{Type: proto.TypePosition})
	a.wait(proto.TypeError)
	a.send(proto.Message{Type: proto.TypePosition, Position: &proto.Position{Lat: 14.7, Lon: -17.4, Accuracy: 8}})
	a.send(proto.Message{Type: "inconnu"})
	a.wait(proto.TypeError) // la position a donc été traitée
	if p := b.where.Get("A"); p == nil || p.Lat != 14.7 {
		t.Fatalf("position : %+v", p)
	}

	d.NoLocation = true
	if err := b.store.SetDevice(d); err != nil {
		t.Fatal(err)
	}
	b.where.Forget("A")
	a.send(proto.Message{Type: proto.TypePosition, Position: &proto.Position{Lat: 1, Lon: 1}})
	a.send(proto.Message{Type: "inconnu"})
	a.wait(proto.TypeError)
	if b.where.Get("A") != nil {
		t.Error("position gardée alors que le suivi est coupé")
	}
}

func TestBatterie(t *testing.T) {
	b := newBench(t)
	token, err := b.store.AddDevice(store.Device{ID: "A", Label: "A", Groups: []uint16{1}})
	if err != nil {
		t.Fatal(err)
	}
	a := b.connect("A", token, false)
	a.send(proto.Message{Type: proto.TypeBattery, Battery: &proto.Battery{Level: 15, Charging: true}})
	a.send(proto.Message{Type: proto.TypeBattery, Battery: &proto.Battery{Level: 101}})
	a.wait(proto.TypeError)
	if s := b.power.Get("A"); s == nil || s.Level != 15 || !s.Charging {
		t.Errorf("batterie : %+v", s)
	}
}

func TestConsoleDansUnGroupe(t *testing.T) {
	b := newBench(t)
	var valid atomic.Bool
	valid.Store(true)
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b.server.Console(w, r, "admin", 1, "", false, valid.Load)
	}))
	defer web.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, _, err := websocket.Dial(ctx, web.URL, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {"https://ailleurs.example"}}})
	if err == nil {
		t.Fatal("une page d'un autre site doit être refusée")
	}
	ws, _, err := websocket.Dial(ctx, web.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()
	wait := func(kind string) proto.Message {
		t.Helper()
		for {
			_, data, err := ws.Read(ctx)
			if err != nil {
				t.Fatalf("%s non reçu : %v", kind, err)
			}
			var m proto.Message
			if json.Unmarshal(data, &m) == nil && m.Type == kind {
				return m
			}
		}
	}
	send := func(kind string) {
		t.Helper()
		if err := ws.Write(ctx, websocket.MessageText, []byte(`{"type":"`+kind+`"}`)); err != nil {
			t.Fatal(err)
		}
	}
	wait(proto.TypeJoined)
	a := b.radio("A", 5, true)

	// La console, plus prioritaire, prend la parole à la radio, qui l'entend.
	a.send(proto.Message{Type: proto.TypeRequest})
	a.wait(proto.TypeGranted)
	if m := wait(proto.TypeTaken); m.Speaker.Label == "" {
		t.Error("orateur sans nom")
	}
	send(proto.TypeRequest)
	wait(proto.TypeGranted)
	if m := a.wait(proto.TypeTaken); m.Speaker.Label != "Console" {
		t.Errorf("orateur : %+v", m.Speaker)
	}
	frame := proto.Frame{Kind: proto.KindVoice, Group: 1, Opus: []byte("bonjour")}
	if err := ws.Write(ctx, websocket.MessageBinary, frame.Encode()); err != nil {
		t.Fatal(err)
	}
	a.hear("bonjour", true)
	send(proto.TypeRelease)
	wait(proto.TypeIdle)

	// Et l'inverse.
	a.send(proto.Message{Type: proto.TypeRequest})
	a.wait(proto.TypeGranted)
	if err := a.Voice(1, 0, []byte("reçu")); err != nil {
		t.Fatal(err)
	}
	for {
		kind, data, err := ws.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if kind == websocket.MessageBinary {
			if f, err := proto.DecodeFrame(data); err != nil || string(f.Opus) != "reçu" {
				t.Errorf("entendu %q, %v", f.Opus, err)
			}
			return
		}
	}
}

func TestAnnonceDepuisLaConsole(t *testing.T) {
	b := newBench(t)
	if _, err := b.store.AddGroup("Atelier"); err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b.server.Console(w, r, "admin", 0, "", false, func() bool { return true })
	}))
	defer web.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	a := b.radio("A", 0, true)
	tok, err := b.store.AddDevice(store.Device{ID: "C", Label: "Radio C", Groups: []uint16{1, 2}})
	if err != nil {
		t.Fatal(err)
	}
	c := b.connect("C", tok, false)
	c.send(proto.Message{Type: proto.TypeJoin, Group: 2})
	c.wait(proto.TypeJoined)

	ws, _, err := websocket.Dial(ctx, web.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()
	ws.Write(ctx, websocket.MessageText, []byte(`{"type":"floor_request"}`))
	for _, r := range []*radio{a, c} {
		if m := r.wait(proto.TypeTaken); !m.All || m.Speaker.Label != "Console" {
			t.Errorf("annonce : %+v", m)
		}
	}
	frame := proto.Frame{Kind: proto.KindVoice, Opus: []byte("à tous")}
	ws.Write(ctx, websocket.MessageBinary, frame.Encode())
	a.hear("à tous", true)
	c.hear("à tous", false)
	ws.Write(ctx, websocket.MessageText, []byte(`{"type":"floor_release"}`))
	a.wait(proto.TypeIdle)
	c.wait(proto.TypeIdle)
}

func TestTravailleurIsole(t *testing.T) {
	b := newBench(t)
	token, err := b.store.AddDevice(store.Device{ID: "A", Label: "Radio A", Groups: []uint16{1}, LoneWorker: 30})
	if err != nil {
		t.Fatal(err)
	}
	a := b.connect("A", token, false)
	if a.Welcome.LoneWorker != 30 {
		t.Errorf("welcome : %d", a.Welcome.LoneWorker)
	}
	a.send(proto.Message{Type: proto.TypeSOS, Key: "k", Reason: proto.SOSLoneWorker})
	if m := a.wait(proto.TypeSOSReceived); m.Alarm.Reason != proto.SOSLoneWorker {
		t.Errorf("alerte : %+v", m.Alarm)
	}
	if got := b.store.Alarms(); len(got) != 1 || got[0].Reason != proto.SOSLoneWorker {
		t.Errorf("enregistrée : %+v", got)
	}
}

func TestMessagesManques(t *testing.T) {
	b := newBench(t)
	a := b.radio("A", 0, false)
	token, err := b.store.AddDevice(store.Device{ID: "B", Label: "Radio B", Groups: []uint16{1}})
	if err != nil {
		t.Fatal(err)
	}
	o := b.connect("B", token, false)
	opus := []byte{0x58, 1, 2, 3} // SILK, une trame de 60 ms

	var talks []uint64
	for range 2 {
		a.send(proto.Message{Type: proto.TypeRequest})
		a.wait(proto.TypeGranted)
		talks = append(talks, o.wait(proto.TypeTaken).Talk)
		for seq := range uint32(3) {
			if err := a.Voice(1, seq, opus); err != nil {
				t.Fatal(err)
			}
		}
		for range 3 {
			o.hear(string(opus), false)
		}
		a.send(proto.Message{Type: proto.TypeRelease})
		if idle := o.wait(proto.TypeIdle); idle.Talk != talks[len(talks)-1] || idle.Frames != 3 {
			t.Fatalf("fin : %+v", idle)
		}
	}

	// B n'a entendu que le premier en entier. L'historique s'écrit à part : on attend qu'il ait les deux.
	var m proto.Message
	for deadline := time.Now().Add(3 * time.Second); len(m.Missed) < 1; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("manqués : %+v", m)
		}
		o.send(proto.Message{Type: proto.TypeMissed, Group: 1, Talk: talks[0]})
		m = o.wait(proto.TypeMissed)
	}
	if len(m.Missed) != 1 || m.Missed[0].Talk != talks[1] || m.Missed[0].Label != "Radio A" || !m.Missed[0].Audio {
		t.Fatalf("manqués : %+v", m.Missed)
	}
	// Rien entendu en entier avant la coupure : la durée sans réseau suffit.
	o.send(proto.Message{Type: proto.TypeMissed, Group: 1, Offline: 20})
	if m := o.wait(proto.TypeMissed); len(m.Missed) != 2 {
		t.Errorf("manqués pendant la coupure : %+v", m.Missed)
	}
	o.send(proto.Message{Type: proto.TypeMissed, Group: 1})
	if m := o.wait(proto.TypeMissed); len(m.Missed) != 0 {
		t.Errorf("sans repère : %+v", m.Missed)
	}

	get := func(device, token string, talk uint64) (int, []byte) {
		r, _ := http.NewRequest("GET", b.http.URL+"/v1/talk?talk="+strconv.FormatUint(talk, 10), nil)
		r.Header.Set("X-Device", device)
		r.Header.Set("Authorization", "Bearer "+token)
		res, err := b.http.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		return res.StatusCode, body
	}
	code, body := get("B", token, talks[1])
	want := bytes.Repeat(append([]byte{0, byte(len(opus))}, opus...), 3)
	if code != 200 || !bytes.Equal(body, want) {
		t.Errorf("voix : %d %x", code, body)
	}
	if code, _ := get("B", "mauvais", talks[1]); code != http.StatusUnauthorized {
		t.Errorf("jeton faux : %d", code)
	}
	if code, _ := get("B", token, 42); code != http.StatusNotFound {
		t.Errorf("numéro inconnu : %d", code)
	}
}

func TestKeepalive(t *testing.T) {
	b := newBench(t)
	a := b.radio("A", 0, false)
	if a.Welcome.Keepalive <= 0 {
		t.Errorf("welcome : keepalive %d", a.Welcome.Keepalive)
	}
	a.send(proto.Message{Type: proto.TypeKeepalive})
	a.wait(proto.TypeKeepalive)
}

func TestHorsService(t *testing.T) {
	b := newBench(t)
	a := b.radio("A", 0, false)
	if !a.Welcome.Locate {
		t.Fatal("localisation non demandée en service")
	}
	position := func(lat float64) {
		a.send(proto.Message{Type: proto.TypePosition, Position: &proto.Position{Lat: lat, Lon: -17.4, Accuracy: 8}})
		a.send(proto.Message{Type: "inconnu"})
		a.wait(proto.TypeError) // la position a donc été traitée
	}
	position(14.7)

	// L'agent se met hors service : la radio arrête, sa dernière position disparaît, les suivantes sont ignorées.
	a.send(proto.Message{Type: proto.TypeDuty, Off: true})
	if m := a.wait(proto.TypeLocate); m.Locate {
		t.Fatal("localisation toujours demandée hors service")
	}
	if b.where.Get("A") != nil {
		t.Error("dernière position gardée hors service")
	}
	position(14.8)
	if b.where.Get("A") != nil {
		t.Error("position enregistrée hors service")
	}

	// Un SOS se localise quand même.
	a.send(proto.Message{Type: proto.TypeSOS, Key: "k"})
	if m := a.wait(proto.TypeLocate); !m.Locate {
		t.Fatal("SOS sans localisation")
	}
	position(14.9)
	if p := b.where.Get("A"); p == nil || p.Lat != 14.9 {
		t.Fatalf("position du SOS : %+v", p)
	}
	id := b.store.Alarms()[0].ID
	if err := b.alarm.Ack(id, "admin"); err != nil {
		t.Fatal(err)
	}
	a.send(proto.Message{Type: proto.TypeDuty, Off: true}) // redit par la radio : SOS terminé, coupé de nouveau
	if m := a.wait(proto.TypeLocate); m.Locate {
		t.Fatal("localisation gardée après le SOS")
	}

	// De retour en service, la localisation reprend.
	a.send(proto.Message{Type: proto.TypeDuty})
	if m := a.wait(proto.TypeLocate); !m.Locate {
		t.Fatal("localisation non reprise")
	}
}

func TestLocalisationSansGPS(t *testing.T) {
	b := newBench(t)
	token, err := b.store.AddDevice(store.Device{ID: "A", Label: "A", Groups: []uint16{1}})
	if err != nil {
		t.Fatal(err)
	}
	scan := proto.Message{Type: proto.TypeScan, Scan: &proto.Scan{Wifi: []proto.Wifi{{MAC: "00:11:22:33:44:01", DBm: -50}, {MAC: "00:11:22:33:44:02", DBm: -60}}}}
	a := b.connect("A", token, false)
	if a.Welcome.Nearby {
		t.Fatal("relevés demandés alors que l'option est désactivée")
	}
	a.send(scan)
	a.send(proto.Message{Type: proto.TypeScan})
	a.wait(proto.TypeError) // le premier relevé a donc été traité
	if b.where.Get("A") != nil {
		t.Fatal("position sans l'option")
	}
	if err := b.store.SetNearby(store.Nearby{Enabled: true, Key: "cle", MapKey: "carte", Monthly: 10}); err != nil {
		t.Fatal(err)
	}
	a.send(proto.Message{Type: proto.TypeDuty}) // fait revoir la consigne sans attendre
	if m := a.wait(proto.TypeLocate); !m.Locate || !m.Nearby {
		t.Fatalf("consigne : %+v", m)
	}
	a.send(scan)
	for range 200 {
		if b.where.Get("A") != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if p := b.where.Get("A"); p == nil || p.Source != position.Google || p.Lat != 14.6 {
		t.Fatalf("position : %+v", p)
	}
	if a = b.connect("A", token, false); !a.Welcome.Nearby {
		t.Error("consigne absente de welcome")
	}
}

func TestLocalisationLimiteeAuxHeuresDeService(t *testing.T) {
	b := newBench(t)
	now := time.Now().Local()
	// Service d'une minute, il y a deux heures : maintenant est en dehors.
	start := now.Add(-2 * time.Hour)
	rules := b.store.Rules()
	rules.Start, rules.End, rules.LocateOnDuty = start.Format("15:04"), start.Add(time.Minute).Format("15:04"), true
	if err := b.store.SetRules(rules); err != nil {
		t.Fatal(err)
	}
	a := b.radio("A", 0, false)
	if a.Welcome.Locate {
		t.Fatal("localisation demandée en dehors des heures de service")
	}
	a.send(proto.Message{Type: proto.TypePosition, Position: &proto.Position{Lat: 14.7, Lon: -17.4}})
	a.send(proto.Message{Type: "inconnu"})
	a.wait(proto.TypeError)
	if b.where.Get("A") != nil {
		t.Error("position enregistrée en dehors des heures")
	}
}
