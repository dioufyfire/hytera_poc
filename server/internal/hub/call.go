package hub

import (
	"cmp"
	"slices"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/proto"
)

// Un appel privé est un groupe provisoire à deux, avec un numéro que les vrais groupes n'utilisent pas.
// Comme sur une radio, il s'ouvre sans décrocher : l'autre est prévenu et entend tout de suite.
// Il se termine quand l'un raccroche, change de groupe ou se déconnecte, ou après un long silence.

const (
	firstCall = 0x8000
	callIdle  = 30 * time.Second
)

type call struct {
	channel  uint16
	a, b     *Session
	start    time.Time
	last     time.Time // dernière activité
	answered bool      // b a parlé
}

func (c *call) other(s *Session) *Session {
	if c.a == s {
		return c.b
	}
	return c.a
}

func (s *Session) canCall(o *Session) bool {
	return s != o && (s.CallAny || o.answers() || slices.ContainsFunc(s.Allowed, func(g uint16) bool { return slices.Contains(o.Allowed, g) }))
}

// answers dit si une radio peut appeler cette console, quels que soient ses groupes : en attente d'appel, ou à
// l'écoute d'un groupe. Une annonce générale ou un appel lancé par la console ne reçoit pas d'appel.
func (o *Session) answers() bool {
	return o.User != "" && (o.Desk || len(o.Allowed) > 0)
}

// Contacts envoie à une radio la liste de celles qu'elle peut appeler : connectées, avec un groupe en commun.
// La console, nommée console, vient en tête et une seule fois, même si plusieurs onglets sont ouverts : l'appel va à
// celle qui est libre, de préférence à l'écoute d'un groupe. Absente, elle reste dans la liste avec le numéro 0, et
// son appel échoue comme celui d'une radio hors ligne.
func (h *Hub) Contacts(s *Session, console string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	list := []proto.Speaker{}
	var desk *Session
	for _, o := range h.byDevice {
		switch {
		case !s.canCall(o):
		case o.User == "":
			list = append(list, *speaker(o))
		case o.answers() && freer(o, desk):
			desk = o
		}
	}
	slices.SortFunc(list, func(a, b proto.Speaker) int {
		return cmp.Or(cmp.Compare(a.Label, b.Label), cmp.Compare(a.Session, b.Session))
	})
	first := proto.Speaker{Label: console}
	if desk != nil {
		first.Session = desk.ID
	}
	s.peer.Control(proto.Message{Type: proto.TypeContacts, Contacts: append([]proto.Speaker{first}, list...)})
}

// freer dit si la console o recevra mieux un appel que desk : libre d'abord, puis à l'écoute d'un groupe, où le son
// est déjà ouvert, puis la plus ancienne.
func freer(o, desk *Session) bool {
	switch {
	case desk == nil:
		return true
	case (o.call == nil) != (desk.call == nil):
		return o.call == nil
	case o.Desk != desk.Desk:
		return !o.Desk
	}
	return o.ID < desk.ID
}

// Call appelle une session trouvée dans les contacts.
func (h *Hub) Call(s *Session, target uint32) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, o := range h.byDevice {
		if o.ID == target {
			h.call(s, o)
			return
		}
	}
	h.call(s, nil)
}

// CallDevice appelle une radio par son numéro de série.
func (h *Hub) CallDevice(s *Session, device string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.call(s, h.byDevice[device])
}

func (h *Hub) call(s, o *Session) {
	if h.byDevice[s.Device] != s {
		return
	}
	fail := func(reason string) {
		s.peer.Control(proto.Message{Type: proto.TypeCallFailed, Reason: reason})
	}
	if o == nil || !s.canCall(o) {
		fail(proto.CallOffline)
		return
	}
	// Une radio en SOS reste dans son groupe, où tout le monde l'entend.
	if f := h.floors[o.group]; s.call != nil || o.call != nil || s.sos || o.sos || f != nil && f.holder == o {
		fail(proto.CallBusy)
		return
	}
	channel := h.freeChannel()
	if channel == 0 {
		fail(proto.CallBusy)
		return
	}
	now := h.now()
	c := &call{channel: channel, a: s, b: o, start: now, last: now}
	h.calls[channel] = c
	h.members[channel] = map[*Session]bool{}
	for _, m := range []*Session{s, o} {
		home := m.group
		h.exit(m)
		m.home, m.group, m.call = home, channel, c
		h.members[channel][m] = true
	}
	s.peer.Control(proto.Message{Type: proto.TypeCallStarted, Group: channel, Speaker: speaker(o), Caller: true})
	o.peer.Control(proto.Message{Type: proto.TypeCallStarted, Group: channel, Speaker: speaker(s)})
}

func (h *Hub) freeChannel() uint16 {
	for range firstCall {
		h.nextCall = firstCall | (h.nextCall + 1)
		if h.calls[h.nextCall] == nil {
			return h.nextCall
		}
	}
	return 0
}

// HangUp termine l'appel privé d'une radio, si elle en a un.
func (h *Hub) HangUp(s *Session) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.hangUp(s.call, proto.CallEnded)
}

// hangUp ramène chacun dans son groupe.
func (h *Hub) hangUp(c *call, reason string) {
	if c == nil {
		return
	}
	for _, m := range []*Session{c.a, c.b} {
		if f := h.floors[c.channel]; f != nil && f.holder == m {
			m.peer.Control(proto.Message{Type: proto.TypeRevoked, Group: c.channel, Reason: proto.RevokedTimeout})
		}
		m.call, m.group = nil, 0
		m.peer.Control(proto.Message{Type: proto.TypeCallEnded, Reason: reason})
	}
	h.endFloor(c.channel)
	h.recorder.CallEnded(Call{
		From: c.a.party(), To: c.b.party(), Start: c.start, Duration: h.now().Sub(c.start), Answered: c.answered,
	})
	delete(h.members, c.channel)
	delete(h.calls, c.channel)
	for _, m := range []*Session{c.a, c.b} {
		if m.home != 0 {
			h.enter(m, m.home)
		}
	}
}

func (h *Hub) touch(group uint16) {
	if c := h.calls[group]; c != nil {
		c.last = h.now()
	}
}

func (h *Hub) tickCalls() {
	now := h.now()
	for channel, c := range h.calls {
		if h.floors[channel] == nil && now.Sub(c.last) >= callIdle {
			h.hangUp(c, proto.CallIdle)
		}
	}
}
