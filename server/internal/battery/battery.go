// Package battery garde le dernier niveau de batterie annoncé par chaque radio. Rien n'est enregistré
// sur le disque : les radios le renvoient à chaque connexion.
package battery

import (
	"sync"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/proto"
)

type State struct {
	Level    int       `json:"level"` // pourcentage
	Charging bool      `json:"charging"`
	At       time.Time `json:"at"`
}

type Tracker struct {
	mu   sync.Mutex
	last map[string]State // par numéro de série
}

func New() *Tracker { return &Tracker{last: map[string]State{}} }

// Set garde le niveau envoyé par une radio. Renvoie faux s'il est invalide.
func (t *Tracker) Set(device string, b proto.Battery) bool {
	if b.Level < 0 || b.Level > 100 {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.last[device] = State{b.Level, b.Charging, time.Now().UTC().Truncate(time.Second)}
	return true
}

// Get renvoie le dernier niveau d'une radio, nil s'il est inconnu.
func (t *Tracker) Get(device string) *State {
	t.mu.Lock()
	defer t.mu.Unlock()
	if s, ok := t.last[device]; ok {
		return &s
	}
	return nil
}

func (t *Tracker) Forget(device string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.last, device)
}
