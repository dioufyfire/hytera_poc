package main

import (
	"net/netip"
	"time"

	"github.com/dioufyfire/hytera_poc/tools/voice-proto/wire"
)

const (
	clientTimeout = 15 * time.Second // sans nouvelles, le client quitte le groupe
	floorTimeout  = time.Second      // sans voix, la parole est libérée
)

// key : un même client peut être dans plusieurs groupes.
type key struct {
	addr  netip.AddrPort
	group byte
}

type floor struct {
	holder netip.AddrPort
	last   time.Time
}

// relay contient toute la logique, sans réseau ni horloge, pour être testable.
// Il n'est utilisé que par une seule goroutine : pas de verrou.
type relay struct {
	members map[key]time.Time
	floors  map[byte]floor
	send    func(to netip.AddrPort, data []byte)
}

func newRelay(send func(netip.AddrPort, []byte)) *relay {
	return &relay{members: map[key]time.Time{}, floors: map[byte]floor{}, send: send}
}

func (r *relay) handle(from netip.AddrPort, data []byte, now time.Time) {
	p, ok := wire.Decode(data)
	if !ok {
		return
	}
	k := key{from, p.Group}
	if p.Type == wire.Join {
		r.members[k] = now
		return
	}
	if _, member := r.members[k]; !member {
		return
	}
	f, busy := r.floors[p.Group]
	mine := busy && f.holder == from

	switch p.Type {
	case wire.Request:
		answer := byte(wire.Granted)
		if busy && !mine {
			answer = wire.Denied
		} else {
			r.floors[p.Group] = floor{from, now}
		}
		r.send(from, wire.Packet{Type: answer, Group: p.Group, Seq: p.Seq}.Encode())
	case wire.Voice:
		if mine {
			r.floors[p.Group] = floor{from, now}
			r.broadcast(p.Group, data, from)
		}
	case wire.Release:
		if mine {
			r.free(p.Group)
		}
	}
}

// expire libère la parole et oublie les clients muets.
func (r *relay) expire(now time.Time) {
	for group, f := range r.floors {
		if now.Sub(f.last) > floorTimeout {
			r.free(group)
		}
	}
	for k, last := range r.members {
		if now.Sub(last) > clientTimeout {
			delete(r.members, k)
		}
	}
}

func (r *relay) free(group byte) {
	delete(r.floors, group)
	r.broadcast(group, wire.Packet{Type: wire.Idle, Group: group}.Encode(), netip.AddrPort{})
}

func (r *relay) broadcast(group byte, data []byte, except netip.AddrPort) {
	for k := range r.members {
		if k.group == group && k.addr != except {
			r.send(k.addr, data)
		}
	}
}
