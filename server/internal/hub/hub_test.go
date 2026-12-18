package hub

import (
	"slices"
	"testing"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/proto"
)

type fakePeer struct {
	got    []string // types reçus, hors présence ; "voix" pour une trame
	last   proto.Message
	closed string
}

func (p *fakePeer) Control(m proto.Message) {
	if m.Type != proto.TypePresence {
		p.got = append(p.got, m.Type)
		p.last = m
	}
}
func (p *fakePeer) Voice(proto.Frame) { p.got = append(p.got, "voix") }
func (p *fakePeer) Close(code string) { p.closed = code }

func (p *fakePeer) expect(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(p.got, want) {
		t.Errorf("reçu %v, attendu %v", p.got, want)
	}
	p.got = nil
}

type world struct {
	*Hub
	clock time.Time
}

func newWorld() *world {
	w := &world{clock: time.Unix(1000, 0)}
	w.Hub = New(DefaultLimits, func() time.Time { return w.clock })
	return w
}

// radio connecte une radio et la place dans le groupe 1.
func (w *world) radio(name string, priority int) (*Session, *fakePeer) {
	s, p := &Session{Device: name, Label: name, Priority: priority, Allowed: []uint16{1, 2}}, &fakePeer{}
	w.Connect(s, p, func() {})
	w.Join(s, 1)
	p.got = nil
	return s, p
}

func TestPriseDeParole(t *testing.T) {
	w := newWorld()
	a, pa := w.radio("a", 0)
	b, pb := w.radio("b", 0)
	voice := proto.Frame{Kind: proto.KindVoice, Group: 1}

	w.Voice(a, voice) // sans la parole
	pb.expect(t)
	w.Request(a)
	pa.expect(t, proto.TypeGranted)
	pb.expect(t, proto.TypeTaken)
	w.Request(b)
	pb.expect(t, proto.TypeDenied)
	w.Voice(a, voice)
	w.Voice(b, voice)
	w.Voice(a, proto.Frame{Kind: proto.KindVoice, Group: 2}) // mauvais groupe
	pa.expect(t)
	pb.expect(t, "voix")
	w.Release(b) // n'a pas la parole
	pa.expect(t)
	w.Release(a)
	pa.expect(t, proto.TypeIdle)
	pb.expect(t, proto.TypeIdle)
}

func TestPriorite(t *testing.T) {
	w := newWorld()
	a, pa := w.radio("a", 0)
	chief, pc := w.radio("chef", 10)
	w.Request(a)
	pa.got, pc.got = nil, nil
	w.Request(chief)
	pa.expect(t, proto.TypeRevoked, proto.TypeTaken)
	pc.expect(t, proto.TypeGranted)
	w.Request(a)
	pa.expect(t, proto.TypeDenied)
}

func TestDureesLimites(t *testing.T) {
	w := newWorld()
	a, pa := w.radio("a", 0)
	w.Request(a)
	pa.got = nil
	w.clock = w.clock.Add(2 * time.Second)
	w.Tick()
	pa.expect(t)
	w.clock = w.clock.Add(time.Second)
	w.Tick()
	pa.expect(t, proto.TypeRevoked, proto.TypeIdle)

	w.Request(a)
	for range 59 {
		w.clock = w.clock.Add(time.Second)
		w.Voice(a, proto.Frame{Group: 1})
		w.Request(a) // redemander ne prolonge pas
		w.Tick()
	}
	if slices.Contains(pa.got, proto.TypeRevoked) {
		t.Fatal("parole retirée trop tôt")
	}
	pa.got = nil
	w.clock = w.clock.Add(time.Second)
	w.Tick()
	pa.expect(t, proto.TypeRevoked, proto.TypeIdle)
}

func TestDepartLibereLaParole(t *testing.T) {
	w := newWorld()
	a, _ := w.radio("a", 0)
	b, pb := w.radio("b", 0)
	w.Request(a)
	pb.got = nil
	w.Join(a, 2)
	pb.expect(t, proto.TypeIdle)
	w.Join(a, 1)
	w.Request(a)
	pb.got = nil
	w.Disconnect(a)
	pb.expect(t, proto.TypeIdle)
	w.Disconnect(b)
	if len(w.members) != 0 || len(w.byDevice) != 0 || len(w.floors) != 0 {
		t.Error("il reste des traces des radios parties")
	}
}

func TestReconnexionRemplaceLAncienne(t *testing.T) {
	w := newWorld()
	old, pOld := w.radio("a", 0)
	w.Request(old)
	now, pNow := w.radio("a", 0)
	if pOld.closed != proto.ErrReplaced {
		t.Error("l'ancienne liaison doit être fermée")
	}
	w.Disconnect(old) // arrive en retard, ne doit pas toucher la nouvelle
	w.Join(old, 1)
	w.Request(now)
	pNow.expect(t, proto.TypeGranted)
	if len(w.members[1]) != 1 {
		t.Errorf("%d membres", len(w.members[1]))
	}
}

func TestGroupeInterdit(t *testing.T) {
	w := newWorld()
	a, pa := w.radio("a", 0)
	w.Join(a, 3)
	pa.expect(t, proto.TypeError)
	w.Request(a) // toujours dans le groupe 1
	pa.expect(t, proto.TypeGranted)
}

func TestExclusionEtEtat(t *testing.T) {
	w := newWorld()
	a, _ := w.radio("A", 0)
	_, peerB := w.radio("B", 0)
	w.Request(a)
	if got := w.Online(); got["A"] != (Status{1, true}) || got["B"] != (Status{1, false}) {
		t.Fatalf("état : %v", got)
	}
	peerB.got = nil
	w.Kick("A", proto.ErrUpdated)
	w.Kick("INCONNUE", proto.ErrUpdated) // sans effet
	peerB.expect(t, proto.TypeIdle)      // la parole est rendue
	if _, ok := w.Online()["A"]; ok {
		t.Error("la radio exclue reste en ligne")
	}
	w.Request(a) // une liaison exclue n'a plus aucun droit
	w.Join(a, 1)
	if len(w.Online()) != 1 {
		t.Error("la radio exclue est revenue")
	}
}

func TestMarqueursDesPrisesDeParole(t *testing.T) {
	w := newWorld()
	a, _ := w.radio("a", 0)
	_, pb := w.radio("b", 0)
	w.Request(a)
	first := pb.last.Talk
	if first <= uint64(w.clock.UnixMilli()) {
		t.Fatalf("numéro %d : doit suivre l'heure", first)
	}
	for range 3 {
		w.Voice(a, proto.Frame{Kind: proto.KindVoice, Group: 1})
	}
	w.Release(a)
	if pb.last.Type != proto.TypeIdle || pb.last.Talk != first || pb.last.Frames != 3 {
		t.Errorf("fin : %+v", pb.last)
	}
	w.Request(a)
	if pb.last.Talk != first+1 {
		t.Errorf("numéro suivant : %d", pb.last.Talk)
	}
}
