package main

import (
	"net/netip"
	"testing"
	"time"

	"github.com/dioufyfire/hytera_poc/tools/voice-proto/wire"
)

var (
	alice = netip.MustParseAddrPort("10.0.0.1:1000")
	bob   = netip.MustParseAddrPort("10.0.0.2:1000")
	start = time.Unix(1000, 0)
)

type sent struct {
	to   netip.AddrPort
	kind byte
}

// setup crée un relais avec Alice et Bob dans le groupe 1.
func setup() (*relay, *[]sent) {
	var out []sent
	r := newRelay(func(to netip.AddrPort, data []byte) { out = append(out, sent{to, data[0]}) })
	r.handle(alice, packet(wire.Join), start)
	r.handle(bob, packet(wire.Join), start)
	return r, &out
}

func packet(kind byte) []byte { return wire.Packet{Type: kind, Group: 1}.Encode() }

func expect(t *testing.T, out *[]sent, want ...sent) {
	t.Helper()
	if len(*out) != len(want) {
		t.Fatalf("reçu %v, attendu %v", *out, want)
	}
	for _, w := range want {
		found := false
		for _, o := range *out {
			found = found || o == w
		}
		if !found {
			t.Fatalf("reçu %v, attendu %v", *out, want)
		}
	}
	*out = nil
}

func TestUneSeulePersonneParle(t *testing.T) {
	r, out := setup()
	r.handle(alice, packet(wire.Request), start)
	expect(t, out, sent{alice, wire.Granted})
	r.handle(bob, packet(wire.Request), start)
	expect(t, out, sent{bob, wire.Denied})
	r.handle(alice, packet(wire.Voice), start)
	expect(t, out, sent{bob, wire.Voice})
	r.handle(bob, packet(wire.Voice), start) // sans la parole : ignoré
	expect(t, out)
	r.handle(alice, packet(wire.Release), start)
	expect(t, out, sent{alice, wire.Idle}, sent{bob, wire.Idle})
	r.handle(bob, packet(wire.Request), start)
	expect(t, out, sent{bob, wire.Granted})
}

func TestParoleLibereeSansVoix(t *testing.T) {
	r, out := setup()
	r.handle(alice, packet(wire.Request), start)
	*out = nil
	r.expire(start.Add(500 * time.Millisecond))
	expect(t, out)
	r.expire(start.Add(2 * time.Second))
	expect(t, out, sent{alice, wire.Idle}, sent{bob, wire.Idle})
}

func TestNonMembreEtPaquetCourtIgnores(t *testing.T) {
	r, out := setup()
	r.handle(netip.MustParseAddrPort("10.0.0.3:1"), packet(wire.Request), start)
	r.handle(alice, []byte{wire.Request}, start)
	expect(t, out)
}

func TestClientMuetOublie(t *testing.T) {
	r, _ := setup()
	r.expire(start.Add(20 * time.Second))
	if len(r.members) != 0 {
		t.Fatalf("il reste %d membres", len(r.members))
	}
}
