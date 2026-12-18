package hub

import (
	"slices"

	"github.com/dioufyfire/hytera_poc/server/internal/proto"
)

// Announce donne la parole à s dans tous les groupes écoutés, pour une annonce générale.
// Un groupe où parle quelqu'un de plus prioritaire, en SOS par exemple, est laissé de côté.
// Les appels privés ne sont pas interrompus.
func (h *Hub) Announce(s *Session) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.byDevice[s.Device] != s || h.announce[s] != nil {
		return
	}
	h.hangUp(s.call, proto.CallEnded)
	h.exit(s)
	groups := []uint16{}
	for group := range h.members {
		if h.calls[group] != nil {
			continue
		}
		if f := h.floors[group]; f != nil {
			if !s.outranks(f.holder) {
				continue
			}
			f.holder.peer.Control(proto.Message{Type: proto.TypeRevoked, Group: group, Reason: proto.RevokedPriority})
			h.endFloor(group)
		}
		h.startFloorIn(s, group)
		h.broadcast(group, s, proto.Message{Type: proto.TypeTaken, Group: group, Speaker: speaker(s), All: true, Talk: h.floors[group].talk})
		groups = append(groups, group)
	}
	slices.Sort(groups)
	h.announce[s] = groups
	s.peer.Control(proto.Message{Type: proto.TypeGranted, All: true})
}

func (h *Hub) announceVoice(s *Session, groups []uint16, frame proto.Frame) {
	now := h.now()
	frame.Speaker = s.ID
	for _, group := range groups {
		f := h.floors[group]
		if f == nil || f.holder != s { // reprise par plus prioritaire, ou durée dépassée
			continue
		}
		f.last = now
		f.frames++
		frame.Group = group
		h.recorder.TalkFrame(f.talk, frame)
		for m := range h.members[group] {
			m.peer.Voice(frame)
		}
	}
}

// endAnnounce rend la parole dans les groupes encore tenus par l'annonce.
func (h *Hub) endAnnounce(s *Session) {
	groups, ok := h.announce[s]
	if !ok {
		return
	}
	delete(h.announce, s)
	for _, group := range groups {
		if f := h.floors[group]; f != nil && f.holder == s {
			h.free(group)
		}
	}
}
