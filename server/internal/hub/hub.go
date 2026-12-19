// Package hub contient les règles du service : présence, groupes et prise de parole.
// Il ne connaît ni le réseau ni le chiffrement, ce qui le rend simple à tester.
package hub

import (
	"slices"
	"sync"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/proto"
)

// Limits règle la prise de parole.
type Limits struct {
	MaxTalk time.Duration // durée maximale d'une prise de parole
	Silence time.Duration // sans voix reçue, la parole est libérée
}

var DefaultLimits = Limits{MaxTalk: 60 * time.Second, Silence: 3 * time.Second}

// Peer est la liaison vers une radio. Ses méthodes ne doivent jamais bloquer.
type Peer interface {
	Control(proto.Message)
	Voice(proto.Frame)
	Close(code string)
}

// Session est une radio connectée. Ses champs privés sont protégés par le verrou du hub.
type Session struct {
	ID       uint32
	Device   string
	Label    string
	User     string // administrateur, si c'est la console
	Priority int
	Allowed  []uint16
	CallAny  bool // peut appeler toutes les radios : la console
	Desk     bool // console qui attend un appel, sans groupe

	peer  Peer
	group uint16 // 0 : aucun
	sos   bool   // en détresse : passe avant toutes les priorités
	call  *call  // appel privé en cours
	home  uint16 // groupe à retrouver après l'appel
}

// outranks dit si s peut couper la parole à o.
func (s *Session) outranks(o *Session) bool {
	if s.sos != o.sos {
		return s.sos
	}
	return s.Priority > o.Priority
}

type floor struct {
	holder *Session
	since  time.Time
	last   time.Time // dernière voix reçue
	talk   uint64    // numéro donné à l'historique et aux radios
	frames int       // trames relayées, pour que les radios sachent si elles ont tout reçu
}

type Hub struct {
	limits Limits
	now    func() time.Time

	mu       sync.Mutex
	nextID   uint32
	byDevice map[string]*Session
	members  map[uint16]map[*Session]bool
	floors   map[uint16]*floor
	calls    map[uint16]*call
	nextCall uint16
	nextTalk uint64
	recorder Recorder
	announce map[*Session][]uint16 // annonces générales en cours : groupes pris par chacune
}

func New(limits Limits, now func() time.Time) *Hub {
	return &Hub{
		limits: limits,
		now:    now,
		// Les numéros de prise de parole partent de l'heure en millisecondes : ils restent croissants après
		// un redémarrage, ce qui permet aux radios de demander ce qui a suivi le dernier message entendu.
		nextTalk: uint64(now().UnixMilli()),
		byDevice: map[string]*Session{},
		members:  map[uint16]map[*Session]bool{},
		floors:   map[uint16]*floor{},
		calls:    map[uint16]*call{},
		announce: map[*Session][]uint16{},
		recorder: recorders{},
	}
}

// Connect enregistre une radio. Si elle était déjà connectée, l'ancienne liaison est fermée.
// ready est appelé avec la session avant que tout autre message puisse partir.
func (h *Hub) Connect(s *Session, peer Peer, ready func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if old := h.byDevice[s.Device]; old != nil {
		h.leave(old)
		old.peer.Close(proto.ErrReplaced)
	}
	h.nextID++
	s.ID, s.peer = h.nextID, peer
	h.byDevice[s.Device] = s
	ready()
}

func (h *Hub) Disconnect(s *Session) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.leave(s)
	if h.byDevice[s.Device] == s { // sinon : déjà remplacée
		delete(h.byDevice, s.Device)
	}
}

// Kick ferme la liaison d'une radio, si elle est connectée, en lui donnant la raison.
func (h *Hub) Kick(device, code string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s := h.byDevice[device]; s != nil {
		h.leave(s)
		delete(h.byDevice, device)
		s.peer.Close(code)
	}
}

// SetEmergency donne ou retire la priorité absolue d'une radio en détresse.
func (h *Hub) SetEmergency(device string, on bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s := h.byDevice[device]; s != nil {
		s.sos = on
	}
}

// GroupOf renvoie le groupe écouté par une radio, 0 si aucun.
func (h *Hub) GroupOf(s *Session) uint16 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return s.group
}

// Send envoie un message à une radio, si elle est connectée.
func (h *Hub) Send(device string, m proto.Message) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s := h.byDevice[device]; s != nil {
		s.peer.Control(m)
	}
}

// Notify envoie un message à toutes les radios autorisées dans un groupe, même si elles
// en écoutent un autre, sauf à la radio except.
func (h *Hub) Notify(group uint16, except string, m proto.Message) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, s := range h.byDevice {
		if id != except && slices.Contains(s.Allowed, group) {
			s.peer.Control(m)
		}
	}
}

// Status décrit une radio connectée.
type Status struct {
	Group   uint16 // 0 : aucun
	Talking bool
}

// Online donne l'état des radios connectées, par numéro de série.
func (h *Hub) Online() map[string]Status {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make(map[string]Status, len(h.byDevice))
	for id, s := range h.byDevice {
		f := h.floors[s.group]
		out[id] = Status{Group: s.group, Talking: f != nil && f.holder == s}
	}
	return out
}

// Join place la radio dans un groupe et la retire du précédent.
func (h *Hub) Join(s *Session, group uint16) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.byDevice[s.Device] != s {
		return
	}
	if !slices.Contains(s.Allowed, group) {
		s.peer.Control(proto.Message{Type: proto.TypeError, Code: proto.ErrGroup, Group: group})
		return
	}
	h.hangUp(s.call, proto.CallEnded)
	h.enter(s, group)
}

func (h *Hub) enter(s *Session, group uint16) {
	if s.group != group {
		h.exit(s)
		s.group = group
		if h.members[group] == nil {
			h.members[group] = map[*Session]bool{}
		}
		h.members[group][s] = true
	}
	joined := proto.Message{Type: proto.TypeJoined, Group: group}
	if f := h.floors[group]; f != nil {
		joined.Speaker = speaker(f.holder)
	}
	s.peer.Control(joined)
	h.presence(group)
}

// Request demande la parole dans le groupe courant.
func (h *Hub) Request(s *Session) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s.group == 0 {
		s.peer.Control(proto.Message{Type: proto.TypeError, Code: proto.ErrGroup})
		return
	}
	f := h.floors[s.group]
	if f != nil && f.holder != s {
		if !s.outranks(f.holder) {
			s.peer.Control(proto.Message{Type: proto.TypeDenied, Group: s.group, Speaker: speaker(f.holder)})
			return
		}
		f.holder.peer.Control(proto.Message{Type: proto.TypeRevoked, Group: s.group, Reason: proto.RevokedPriority})
		h.endFloor(s.group)
		f = nil
	}
	if f == nil { // une demande répétée ne remet pas la durée maximale à zéro
		h.startFloor(s)
		h.touch(s.group)
		h.broadcast(s.group, s, proto.Message{Type: proto.TypeTaken, Group: s.group, Speaker: speaker(s), Talk: h.floors[s.group].talk})
	}
	s.peer.Control(proto.Message{Type: proto.TypeGranted, Group: s.group})
}

func (h *Hub) Release(s *Session) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.announce[s] != nil {
		h.endAnnounce(s)
		return
	}
	if f := h.floors[s.group]; f != nil && f.holder == s {
		h.free(s.group)
	}
}

// Voice relaie une trame au groupe, seulement si la radio a la parole dans ce groupe.
func (h *Hub) Voice(s *Session, frame proto.Frame) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if groups := h.announce[s]; groups != nil {
		h.announceVoice(s, groups, frame)
		return
	}
	f := h.floors[s.group]
	if f == nil || f.holder != s || frame.Group != s.group {
		return
	}
	f.last = h.now()
	f.frames++
	frame.Speaker = s.ID
	h.recorder.TalkFrame(f.talk, frame)
	for m := range h.members[s.group] {
		if m != s {
			m.peer.Voice(frame)
		}
	}
}

// Tick libère la parole des orateurs muets ou trop longs. À appeler plusieurs fois par seconde.
func (h *Hub) Tick() {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.now()
	for group, f := range h.floors {
		if now.Sub(f.since) >= h.limits.MaxTalk || now.Sub(f.last) >= h.limits.Silence {
			f.holder.peer.Control(proto.Message{Type: proto.TypeRevoked, Group: group, Reason: proto.RevokedTimeout})
			h.free(group)
		}
	}
	h.tickCalls()
}

// leave retire une radio qui part : son correspondant retrouve son groupe.
func (h *Hub) leave(s *Session) {
	h.endAnnounce(s)
	h.hangUp(s.call, proto.CallEnded)
	h.exit(s)
}

// exit retire une radio de son groupe, sans autre effet.
func (h *Hub) exit(s *Session) {
	group := s.group
	if group == 0 {
		return
	}
	delete(h.members[group], s)
	s.group = 0
	if f := h.floors[group]; f != nil && f.holder == s {
		h.free(group)
	}
	if len(h.members[group]) == 0 {
		delete(h.members, group)
		return
	}
	h.presence(group)
}

func (h *Hub) free(group uint16) {
	idle := proto.Message{Type: proto.TypeIdle, Group: group}
	if f := h.floors[group]; f != nil {
		idle.Talk, idle.Frames = f.talk, f.frames
	}
	h.endFloor(group)
	h.touch(group)
	h.broadcast(group, nil, idle)
}

func (h *Hub) presence(group uint16) {
	var online []string
	for m := range h.members[group] {
		online = append(online, m.Label)
	}
	slices.Sort(online)
	h.broadcast(group, nil, proto.Message{Type: proto.TypePresence, Group: group, Online: online})
}

func (h *Hub) broadcast(group uint16, except *Session, m proto.Message) {
	for member := range h.members[group] {
		if member != except {
			member.peer.Control(m)
		}
	}
}

func speaker(s *Session) *proto.Speaker { return &proto.Speaker{Session: s.ID, Label: s.Label} }
