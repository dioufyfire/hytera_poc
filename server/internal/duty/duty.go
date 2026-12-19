// Package duty décide si une radio doit être localisée. La position n'est suivie que pendant le travail :
// l'agent peut se mettre « hors service » depuis sa radio, et l'organisation peut couper la localisation
// en dehors des heures de service. Un SOS en cours passe avant les deux : l'agent demande de l'aide.
// C'est ce qu'attend la CDP pour la géolocalisation des salariés (délibération 2020-00491).
package duty

import (
	"slices"
	"sync"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/store"
)

type Tracker struct {
	store *store.Store
	now   func() time.Time

	mu  sync.Mutex
	off map[string]bool // radios hors service, d'après leur dernier message ; oublié au redémarrage, la radio le redit
}

func New(st *store.Store, now func() time.Time) *Tracker {
	return &Tracker{store: st, now: now, off: map[string]bool{}}
}

// SetOff note l'état annoncé par la radio. Renvoie vrai s'il a changé.
func (t *Tracker) SetOff(device string, off bool) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.off[device] == off {
		return false
	}
	if off {
		t.off[device] = true
	} else {
		delete(t.off, device)
	}
	return true
}

// Off dit si l'agent s'est mis hors service.
func (t *Tracker) Off(device string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.off[device]
}

// Forget oublie une radio supprimée.
func (t *Tracker) Forget(device string) { t.SetOff(device, false) }

// Locating dit si la radio d doit envoyer sa position maintenant.
func (t *Tracker) Locating(d store.Device) bool {
	if d.NoLocation {
		return false
	}
	if slices.ContainsFunc(t.store.Alarms(), func(a store.Alarm) bool { return a.Device == d.ID && a.Active() }) {
		return true
	}
	if t.Off(d.ID) {
		return false
	}
	return t.InHours()
}

// InHours dit si l'heure permet la localisation : toujours, sauf si l'organisation l'a limitée aux heures
// de service.
func (t *Tracker) InHours() bool {
	r := t.store.Rules()
	return !r.LocateOnDuty || r.OnDuty(t.now().Local())
}
