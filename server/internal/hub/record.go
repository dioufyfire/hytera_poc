package hub

import (
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/proto"
)

// Party est une personne qui parle ou qui est appelée.
type Party struct {
	Device string `json:"device"`
	User   string `json:"user,omitempty"` // administrateur, si c'est la console
	Label  string `json:"label"`
}

// Talk est une prise de parole dans un groupe, ou dans l'appel privé avec To.
type Talk struct {
	ID    uint64
	From  Party
	Group uint16
	To    *Party
}

// Call est un appel privé terminé.
type Call struct {
	From, To Party
	Start    time.Time
	Duration time.Duration
	Answered bool // la personne appelée a parlé
}

// Recorder reçoit l'activité pour l'historique. Le hub l'appelle pendant qu'il distribue la voix :
// ses méthodes ne doivent jamais bloquer.
type Recorder interface {
	TalkStarted(Talk)
	TalkFrame(talk uint64, f proto.Frame)
	TalkEnded(talk uint64)
	CallEnded(Call)
}

// Record choisit qui reçoit l'activité. À appeler avant la première connexion.
func (h *Hub) Record(r ...Recorder) { h.recorder = recorders(r) }

type recorders []Recorder

func (all recorders) TalkStarted(t Talk) {
	for _, r := range all {
		r.TalkStarted(t)
	}
}

func (all recorders) TalkFrame(talk uint64, f proto.Frame) {
	for _, r := range all {
		r.TalkFrame(talk, f)
	}
}

func (all recorders) TalkEnded(talk uint64) {
	for _, r := range all {
		r.TalkEnded(talk)
	}
}

func (all recorders) CallEnded(c Call) {
	for _, r := range all {
		r.CallEnded(c)
	}
}

func (s *Session) party() Party { return Party{s.Device, s.User, s.Label} }

func (h *Hub) startFloor(s *Session) { h.startFloorIn(s, s.group) }

func (h *Hub) startFloorIn(s *Session, group uint16) {
	now := h.now()
	h.nextTalk++
	h.floors[group] = &floor{holder: s, since: now, last: now, talk: h.nextTalk}
	t := Talk{ID: h.nextTalk, From: s.party(), Group: group}
	if s.call != nil {
		to := s.call.other(s).party()
		t.Group, t.To = 0, &to
		s.call.answered = s.call.answered || s == s.call.b
	}
	h.recorder.TalkStarted(t)
}

// endFloor oublie la prise de parole en cours, sans prévenir le groupe.
func (h *Hub) endFloor(group uint16) {
	if f := h.floors[group]; f != nil {
		delete(h.floors, group)
		h.recorder.TalkEnded(f.talk)
	}
}
