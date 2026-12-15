// Package alarm suit les alertes SOS : une radio la déclenche, son groupe et la console sont
// prévenus, un responsable la prend en charge. Une alerte survit aux coupures et aux redémarrages.
package alarm

import (
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/hub"
	"github.com/dioufyfire/hytera_poc/server/internal/proto"
	"github.com/dioufyfire/hytera_poc/server/internal/store"
)

type Center struct {
	store *store.Store
	hub   *hub.Hub
	log   *slog.Logger

	mu       sync.Mutex // une alerte à la fois : déclenchement et prise en charge ne se croisent pas
	watchers map[chan struct{}]bool
}

func New(st *store.Store, h *hub.Hub, log *slog.Logger) *Center {
	return &Center{store: st, hub: h, log: log, watchers: map[chan struct{}]bool{}}
}

// Raise traite un SOS. La radio le renvoie, avec la même clé, jusqu'à recevoir une réponse.
// reason vaut lone_worker quand le travailleur isolé n'a pas répondu, vide pour un appui sur SOS.
func (c *Center) Raise(s *hub.Session, key, reason string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.hub.HangUp(s) // son groupe doit l'entendre
	group := c.hub.GroupOf(s)
	if group == 0 && len(s.Allowed) > 0 {
		group = s.Allowed[0]
	}
	a, created, err := c.store.RaiseAlarm(store.Alarm{
		Key: key, Device: s.Device, Label: s.Label, Group: group, Reason: reason, RaisedAt: time.Now().UTC(),
	})
	if err != nil { // sans réponse, la radio réessaiera
		c.log.Error("SOS NON ENREGISTRÉ", "radio", s.Device, "err", err)
		return
	}
	if !a.Active() { // déjà prise en charge, la radio ne l'avait pas su
		c.hub.Send(s.Device, own(a, cleared(a)))
		return
	}
	c.hub.SetEmergency(s.Device, true)
	c.hub.Send(s.Device, own(a, proto.Message{Type: proto.TypeSOSReceived, Alarm: public(a)}))
	if created {
		c.log.Warn("SOS", "radio", a.Device, "nom", a.Label, "groupe", a.Group, "alerte", a.ID, "raison", a.Reason)
		c.hub.Notify(a.Group, a.Device, proto.Message{Type: proto.TypeSOS, Alarm: public(a)})
		c.publish()
	}
}

// Ack prend une alerte en charge au nom d'un administrateur.
func (c *Center) Ack(id uint32, by string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	a, changed, err := c.store.AckAlarm(id, by, time.Now().UTC())
	if err != nil || !changed {
		return err
	}
	c.hub.SetEmergency(a.Device, false)
	c.hub.Send(a.Device, own(a, cleared(a)))
	c.hub.Notify(a.Group, a.Device, cleared(a))
	c.publish()
	return nil
}

// Connected informe une radio qui arrive des alertes en cours.
func (c *Center) Connected(s *hub.Session) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, a := range c.store.Alarms() {
		switch {
		case !a.Active():
		case a.Device == s.Device:
			c.hub.SetEmergency(s.Device, true)
		case slices.Contains(s.Allowed, a.Group):
			c.hub.Send(s.Device, proto.Message{Type: proto.TypeSOS, Alarm: public(a)})
		}
	}
}

// Watch prévient à chaque changement d'alerte, jusqu'à l'appel de stop.
func (c *Center) Watch() (changes <-chan struct{}, stop func()) {
	w := make(chan struct{}, 1)
	c.mu.Lock()
	c.watchers[w] = true
	c.mu.Unlock()
	return w, func() {
		c.mu.Lock()
		delete(c.watchers, w)
		c.mu.Unlock()
	}
}

func (c *Center) publish() {
	for w := range c.watchers {
		select {
		case w <- struct{}{}:
		default: // un signal attend déjà
		}
	}
}

func public(a store.Alarm) *proto.Alarm {
	return &proto.Alarm{ID: a.ID, Label: a.Label, Group: a.Group, Reason: a.Reason}
}

// own ajoute la clé de l'alerte, pour que la radio en détresse reconnaisse la sienne.
func own(a store.Alarm, m proto.Message) proto.Message {
	m.Key = a.Key
	return m
}

func cleared(a store.Alarm) proto.Message {
	return proto.Message{Type: proto.TypeSOSCleared, Alarm: public(a), By: a.AckedBy}
}
