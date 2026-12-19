package hub

import (
	"slices"
	"testing"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/proto"
)

func TestAppelPrive(t *testing.T) {
	w := newWorld()
	a, pa := w.radio("a", 0)
	b, pb := w.radio("b", 0)
	c, pc := w.radio("c", 0)
	pa.got, pb.got = nil, nil

	w.Call(a, b.ID)
	pa.expect(t, proto.TypeCallStarted)
	pb.expect(t, proto.TypeCallStarted)
	if a.group != b.group || a.group < firstCall {
		t.Fatalf("canal : %d et %d", a.group, b.group)
	}
	w.Request(a)
	w.Voice(a, proto.Frame{Group: a.group})
	pb.expect(t, proto.TypeTaken, "voix")
	pc.expect(t) // le groupe n'entend rien
	pa.got = nil
	w.Call(c, a.ID)
	pc.expect(t, proto.TypeCallFailed) // occupé

	w.HangUp(b)
	pa.expect(t, proto.TypeRevoked, proto.TypeCallEnded, proto.TypeJoined)
	pb.expect(t, proto.TypeCallEnded, proto.TypeJoined)
	if a.group != 1 || b.group != 1 || len(w.calls) != 0 || w.members[a.group][a] != true {
		t.Error("chacun doit retrouver son groupe")
	}
	w.HangUp(b) // sans effet
	pb.expect(t)
}

func TestFinDAppel(t *testing.T) {
	w := newWorld()
	a, pa := w.radio("a", 0)
	b, _ := w.radio("b", 0)
	w.Join(b, 2)
	w.Call(a, b.ID)
	pa.got = nil
	for range 3 { // la conversation garde l'appel ouvert
		w.clock = w.clock.Add(callIdle - time.Second)
		w.Request(b)
		w.Release(b)
		w.Tick()
	}
	if a.call == nil {
		t.Fatal("appel terminé trop tôt")
	}
	w.clock = w.clock.Add(callIdle)
	w.Tick()
	if a.call != nil || a.group != 1 || b.group != 2 {
		t.Errorf("après le silence : %d et %d", a.group, b.group)
	}

	w.Call(a, b.ID)
	w.Disconnect(b)
	if a.call != nil || a.group != 1 {
		t.Error("le départ de l'un doit libérer l'autre")
	}
	pa.got = nil
	w.Call(a, b.ID)
	pa.expect(t, proto.TypeCallFailed)
}

func TestAppelsRefuses(t *testing.T) {
	w := newWorld()
	a, pa := w.radio("a", 0)
	b, _ := w.radio("b", 0)
	apart, p := &Session{Device: "x", Label: "x", Allowed: []uint16{3}}, &fakePeer{}
	w.Connect(apart, p, func() {})
	pa.got = nil
	w.Call(a, apart.ID) // aucun groupe en commun
	pa.expect(t, proto.TypeCallFailed)
	w.Call(a, a.ID)
	pa.expect(t, proto.TypeCallFailed)
	w.Request(b)
	pa.got = nil
	w.Call(a, b.ID) // en train de parler
	pa.expect(t, proto.TypeCallFailed)
	w.Release(b)
	w.SetEmergency("b", true)
	pa.got = nil
	w.Call(a, b.ID)
	pa.expect(t, proto.TypeCallFailed)

	console, pc := &Session{Device: "console:1", Label: "Console", CallAny: true}, &fakePeer{}
	w.Connect(console, pc, func() {})
	w.CallDevice(console, "x")
	pc.expect(t, proto.TypeCallStarted)
	w.HangUp(console)
	pc.expect(t, proto.TypeCallEnded) // pas de groupe à retrouver
	if console.group != 0 || apart.group != 0 {
		t.Error("sans groupe avant, sans groupe après")
	}
}

func TestContactConsole(t *testing.T) {
	w := newWorld()
	a, pa := w.radio("a", 0)
	w.radio("b", 0)
	labels := func() (out []string, first uint32) {
		pa.got = nil
		w.Contacts(a, "Console")
		for _, c := range pa.last.Contacts {
			out = append(out, c.Label)
		}
		return out, pa.last.Contacts[0].Session
	}
	if got, id := labels(); !slices.Equal(got, []string{"Console", "b"}) || id != 0 {
		t.Fatalf("console absente : %v, numéro %d", got, id)
	}
	w.Call(a, 0)
	pa.expect(t, proto.TypeContacts, proto.TypeCallFailed)

	// Deux onglets de console dans le groupe 1, le premier occupé par un appel : l'appel va au second.
	busy := &Session{Device: "console:1", Label: "Console", User: "admin", CallAny: true, Allowed: []uint16{1}}
	w.Connect(busy, &fakePeer{}, func() {})
	w.Join(busy, 1)
	free := &Session{Device: "console:2", Label: "Console", User: "admin", CallAny: true, Allowed: []uint16{1}}
	pf := &fakePeer{}
	w.Connect(free, pf, func() {})
	w.Join(free, 1)
	w.CallDevice(busy, "b")
	got, id := labels()
	if !slices.Equal(got, []string{"Console", "b"}) || id != free.ID {
		t.Fatalf("contacts : %v, numéro %d au lieu de %d", got, id, free.ID)
	}
	pf.got = nil
	w.Call(a, id)
	pf.expect(t, proto.TypeCallStarted)
}

func TestConsoleEnAttente(t *testing.T) {
	w := newWorld()
	a, pa := w.radio("a", 0)
	contact := func() uint32 {
		pa.got = nil
		w.Contacts(a, "Console")
		return pa.last.Contacts[0].Session
	}
	// Une annonce générale ne reçoit pas d'appel.
	w.Connect(&Session{Device: "console:annonce", User: "admin", CallAny: true}, &fakePeer{}, func() {})
	if id := contact(); id != 0 {
		t.Fatalf("annonce appelable : %d", id)
	}

	// Console ouverte sans groupe : joignable par une radio de n'importe quel groupe.
	desk := &Session{Device: "console:attente", Label: "Console", User: "admin", CallAny: true, Desk: true}
	pd := &fakePeer{}
	w.Connect(desk, pd, func() {})
	if id := contact(); id != desk.ID {
		t.Fatalf("console en attente : %d au lieu de %d", id, desk.ID)
	}

	// À l'écoute d'un groupe que la radio n'a pas, une console passe avant celle en attente : son son est ouvert.
	heard := &Session{Device: "console:groupe", Label: "Console", User: "admin", CallAny: true, Allowed: []uint16{9}}
	w.Connect(heard, &fakePeer{}, func() {})
	w.Join(heard, 9)
	if id := contact(); id != heard.ID {
		t.Fatalf("console à l'écoute : %d au lieu de %d", id, heard.ID)
	}
	w.Disconnect(heard)

	w.Call(a, contact())
	pd.expect(t, proto.TypeCallStarted)
	w.HangUp(desk)
	pd.expect(t, proto.TypeCallEnded) // pas de groupe à retrouver
	if desk.group != 0 || a.group != 1 {
		t.Errorf("après l'appel : %d et %d", desk.group, a.group)
	}
}
