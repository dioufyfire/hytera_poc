// Package position garde la dernière position de chaque radio, sans historique des trajets.
package position

import (
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/proto"
)

const maxAge = 24 * time.Hour // au-delà, l'âge annoncé par la radio n'est pas crédible

type Position struct {
	Lat      float64   `json:"lat"`
	Lon      float64   `json:"lon"`
	Accuracy float64   `json:"accuracy"`        // rayon en mètres
	Speed    float64   `json:"speed,omitempty"` // km/h, si le GPS la donne
	At       time.Time `json:"at"`              // heure du serveur : celle de la radio peut être fausse
}

// Tracker tient les positions en mémoire et les enregistre de temps en temps, dans un fichier à part :
// elles changent trop souvent pour réécrire à chaque fois les réglages.
type Tracker struct {
	path string
	log  *slog.Logger

	mu      sync.Mutex
	last    map[string]Position // par numéro de série
	changed bool
}

// Open relit les positions enregistrées. Un fichier absent ou abîmé n'empêche pas de démarrer.
func Open(path string, log *slog.Logger) *Tracker {
	t := &Tracker{path: path, log: log, last: map[string]Position{}}
	raw, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(raw, &t.last)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Warn("positions enregistrées illisibles", "err", err)
	}
	if t.last == nil {
		t.last = map[string]Position{}
	}
	return t
}

// Set enregistre la position envoyée par une radio. Renvoie faux si elle est invalide.
func (t *Tracker) Set(device string, p proto.Position) bool {
	age := time.Duration(p.Age) * time.Second
	if p.Lat < -90 || p.Lat > 90 || p.Lon < -180 || p.Lon > 180 || p.Accuracy < 0 || p.Speed < 0 || p.Speed > 500 || p.Age < 0 || p.Age > int(maxAge/time.Second) {
		return false
	}
	next := Position{p.Lat, p.Lon, p.Accuracy, p.Speed, time.Now().UTC().Add(-age).Truncate(time.Second)}
	t.mu.Lock()
	defer t.mu.Unlock()
	if old, ok := t.last[device]; !ok || !next.At.Before(old.At) {
		t.last[device] = next
		t.changed = true
	}
	return true
}

// Get renvoie la dernière position d'une radio, nil si elle est inconnue.
func (t *Tracker) Get(device string) *Position {
	t.mu.Lock()
	defer t.mu.Unlock()
	if p, ok := t.last[device]; ok {
		return &p
	}
	return nil
}

// Forget efface la position d'une radio, aussi sur le disque.
func (t *Tracker) Forget(device string) {
	t.mu.Lock()
	_, known := t.last[device]
	delete(t.last, device)
	t.changed = t.changed || known
	t.mu.Unlock()
	if known {
		t.Save()
	}
}

// Save enregistre les positions si elles ont changé.
func (t *Tracker) Save() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.changed {
		return
	}
	raw, err := json.Marshal(t.last)
	if err == nil {
		err = os.WriteFile(t.path+".tmp", raw, 0o600)
	}
	if err == nil {
		err = os.Rename(t.path+".tmp", t.path)
	}
	if err != nil {
		t.log.Error("positions non enregistrées", "err", err)
		return
	}
	t.changed = false
}
