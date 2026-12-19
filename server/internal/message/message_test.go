package message

import (
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/hub"
	"github.com/dioufyfire/hytera_poc/server/internal/proto"
	"github.com/dioufyfire/hytera_poc/server/internal/store"
)

type peer struct{ got []proto.Message }

func (p *peer) Control(m proto.Message) {
	if strings.HasPrefix(m.Type, "text") {
		p.got = append(p.got, m)
	}
}
func (p *peer) Voice(proto.Frame) {}
func (p *peer) Close(string)      {}

// take renvoie le seul message reçu depuis le dernier appel.
func (p *peer) take(t *testing.T, kind string) proto.Message {
	t.Helper()
	if len(p.got) != 1 || p.got[0].Type != kind {
		t.Fatalf("reçu %+v, attendu un seul %s", p.got, kind)
	}
	m := p.got[0]
	p.got = nil
	return m
}

type bench struct {
	*Center
	t    *testing.T
	path string
}

func newBench(t *testing.T) *bench {
	dir := t.TempDir()
	if err := store.Create(filepath.Join(dir, "ptt.json"), "Général"); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(dir, "ptt.json"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	for _, id := range []string{"A", "B", "C"} {
		if _, err := st.AddDevice(store.Device{ID: id, Label: "Radio " + id, Groups: []uint16{1}}); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, "messages.json")
	h := hub.New(hub.DefaultLimits, time.Now)
	return &bench{Open(path, st, h, slog.New(slog.NewTextHandler(io.Discard, nil))), t, path}
}

func (b *bench) connect(id string) (*hub.Session, *peer) {
	s, p := &hub.Session{Device: id, Label: "Radio " + id, Allowed: []uint16{1}}, &peer{}
	b.hub.Connect(s, p, func() {})
	b.Connected(s)
	return s, p
}

func TestMessageAuGroupe(t *testing.T) {
	b := newBench(t)
	_, pa := b.connect("A")
	if err := b.FromConsole("admin", 1, "", " Rendez-vous à 14 h "); err != nil {
		t.Fatal(err)
	}
	m := pa.take(t, proto.TypeText).Text
	if m.Text != "Rendez-vous à 14 h" || m.Label != "Console" || m.Group != 1 {
		t.Errorf("reçu %+v", m)
	}
	b.Mark("A", m.ID, Read)
	b.Mark("A", m.ID, Received) // en retard : reste lu
	b.Mark("inconnue", m.ID, Read)
	_, pb := b.connect("B") // éteinte au moment de l'envoi
	pb.take(t, proto.TypeText)
	b.Mark("B", m.ID, Received)
	if s := b.List()[0].Status; len(s) != 3 || s["A"] != Read || s["B"] != Received || s["C"] != Waiting {
		t.Errorf("suivi : %v", s)
	}

	b.Save()
	b.Center = Open(b.path, b.store, b.hub, b.log) // redémarrage
	_, pa = b.connect("A")
	if len(pa.got) != 0 {
		t.Error("un message lu ne doit pas revenir")
	}
	_, pb = b.connect("B") // reçu mais pas lu
	pb.take(t, proto.TypeText)
	b.Forget("B")
	_, pb = b.connect("B")
	if len(pb.got) != 0 {
		t.Error("radio supprimée : messages oubliés")
	}
}

func TestReponseDUneRadio(t *testing.T) {
	b := newBench(t)
	a, pa := b.connect("A")
	bob, pb := b.connect("B")
	b.FromConsole("admin", 0, "A", "Où êtes-vous ?")
	id := pa.take(t, proto.TypeText).Text.ID
	if len(pb.got) != 0 {
		t.Error("message privé reçu par une autre radio")
	}
	b.FromRadio(bob, "x", proto.Text{Reply: id, Text: "Oui"}) // pas destinataire
	pb.take(t, proto.TypeTextFailed)
	for range 2 { // renvoyé, la réponse du serveur s'est perdue
		b.FromRadio(a, "k1", proto.Text{Reply: id, Text: "Oui"})
		pa.take(t, proto.TypeTextSent)
	}
	if l := b.List(); len(l) != 2 || l[1].From != "A" || l[1].To != "" || l[1].Group != 0 {
		t.Errorf("messages : %+v", l)
	}

	b.FromRadio(a, "k2", proto.Text{Group: 1, Text: "Bien reçu"}) // au groupe, sauf à soi
	pa.take(t, proto.TypeTextSent)
	m := pb.take(t, proto.TypeText).Text
	b.FromRadio(bob, "k1", proto.Text{Reply: m.ID, Text: "Merci"}) // la clé ne compte que par radio
	pb.take(t, proto.TypeTextSent)
	if got := pa.take(t, proto.TypeText).Text; got.Text != "Merci" || got.Group != 0 {
		t.Errorf("réponse : %+v", got)
	}
	b.FromRadio(a, "k3", proto.Text{Group: 2, Text: "Oui"}) // groupe non autorisé
	pa.take(t, proto.TypeTextFailed)
}

func TestMessagesRefuses(t *testing.T) {
	b := newBench(t)
	var invalid store.InvalidError
	for _, c := range []struct {
		group    uint16
		to, text string
	}{{1, "", " "}, {1, "", strings.Repeat("é", MaxText+1)}, {1, "", "a\x00"}, {0, "", "a"}, {1, "A", "a"}} {
		if err := b.FromConsole("admin", c.group, c.to, c.text); !errors.As(err, &invalid) {
			t.Errorf("%+v : %v", c, err)
		}
	}
	if err := b.FromConsole("admin", 9, "", "a"); !errors.Is(err, store.ErrNotFound) {
		t.Error(err)
	}
	if err := b.FromConsole("admin", 0, "Z", "a"); !errors.Is(err, store.ErrNotFound) {
		t.Error(err)
	}
	if err := b.FromConsole("admin", 1, "", strings.Repeat("é", MaxText)); err != nil {
		t.Error(err)
	}
}

func TestMessagesLimites(t *testing.T) {
	b := newBench(t)
	for range maxKept + 5 {
		b.list = append(b.list, Message{ID: uint32(len(b.list) + 1), At: time.Now(), Status: map[string]Status{"A": Waiting}})
	}
	b.FromConsole("admin", 0, "A", "dernier")
	if len(b.list) != maxKept {
		t.Errorf("%d messages gardés", len(b.list))
	}
	_, p := b.connect("A")
	if len(p.got) != maxWaiting || p.got[maxWaiting-1].Text.Text != "dernier" {
		t.Errorf("%d messages renvoyés", len(p.got))
	}
	b.list[maxKept-1].At = time.Now().Add(-expiry)
	_, p = b.connect("A")
	if p.got[maxWaiting-1].Text.Text == "dernier" {
		t.Error("message trop ancien renvoyé")
	}
}

func TestMessagesAnciensEffaces(t *testing.T) {
	b := newBench(t)
	for _, text := range []string{"vieux", "récent"} {
		if err := b.FromConsole("admin", 1, "", text); err != nil {
			t.Fatal(err)
		}
	}
	b.mu.Lock()
	b.list[0].At = time.Now().AddDate(0, 0, -91) // au-delà des 90 jours par défaut
	b.mu.Unlock()
	revision := b.Revision()
	b.Purge()
	if got := b.List(); len(got) != 1 || got[0].Text != "récent" || b.Revision() == revision {
		t.Fatalf("après purge : %+v", got)
	}
	again := Open(b.path, b.store, b.hub, b.log) // effacé aussi sur le disque
	if got := again.List(); len(got) != 1 {
		t.Fatalf("relu : %+v", got)
	}
}
