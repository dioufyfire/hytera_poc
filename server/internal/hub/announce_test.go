package hub

import (
	"testing"

	"github.com/dioufyfire/hytera_poc/server/internal/proto"
)

func TestAnnonceGenerale(t *testing.T) {
	w := newWorld()
	a, pa := w.radio("a", 0)     // groupe 1
	b, pb := w.radio("b", 0)     // groupe 2, en train de parler
	sos, ps := w.radio("sos", 0) // groupe 3 avec x, en détresse
	x, px := w.radio("x", 0)
	for _, s := range []*Session{sos, x} {
		s.Allowed = append(s.Allowed, 3)
		w.Join(s, 3)
	}
	w.Join(b, 2)
	w.SetEmergency("sos", true)
	w.Request(b)
	w.Request(sos)
	for _, p := range []*fakePeer{pa, pb, ps, px} {
		p.got = nil
	}

	console := &Session{Device: "console:1", Label: "Console", Priority: 10}
	pc := &fakePeer{}
	w.Connect(console, pc, func() {})
	w.Announce(console)
	pc.expect(t, proto.TypeGranted)
	pa.expect(t, proto.TypeTaken)
	pb.expect(t, proto.TypeRevoked, proto.TypeTaken) // coupée : la console est plus prioritaire
	ps.expect(t)                                     // le SOS garde la parole dans son groupe
	px.expect(t)

	w.Voice(console, proto.Frame{Kind: proto.KindVoice})
	pa.expect(t, "voix")
	pb.expect(t, "voix")
	px.expect(t)
	w.Request(a)
	pa.expect(t, proto.TypeDenied)

	w.Release(console)
	pa.expect(t, proto.TypeIdle)
	pb.expect(t, proto.TypeIdle)
	ps.expect(t)
	w.Voice(console, proto.Frame{Kind: proto.KindVoice})
	pa.expect(t)
}

func TestAnnonceCouperParDepart(t *testing.T) {
	w := newWorld()
	_, pa := w.radio("a", 0)
	console := &Session{Device: "console:1", Label: "Console", Priority: 10}
	w.Connect(console, &fakePeer{}, func() {})
	w.Announce(console)
	pa.expect(t, proto.TypeTaken)
	w.Disconnect(console)
	pa.expect(t, proto.TypeIdle)
	if len(w.announce) != 0 || len(w.floors) != 0 {
		t.Error("annonce non terminée")
	}
}
