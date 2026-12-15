// Package watch lève les alertes automatiques : batterie faible, radio hors ligne, arrêt prolongé
// et vitesse excessive. Une alerte disparaît d'elle-même quand la cause cesse.
//
// Rien n'est enregistré sur le disque : après un redémarrage, les radios hors ligne ne sont plus
// connues tant qu'elles n'ont pas été revues en ligne.
package watch

import (
	"log/slog"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/battery"
	"github.com/dioufyfire/hytera_poc/server/internal/hub"
	"github.com/dioufyfire/hytera_poc/server/internal/position"
	"github.com/dioufyfire/hytera_poc/server/internal/store"
)

// Types d'alerte.
const (
	Battery = "battery"
	Offline = "offline"
	Stop    = "stop"
	Speed   = "speed"
)

const (
	moveRadius = 100             // mètres : en deçà, la radio n'a pas bougé (précision du GPS)
	fresh      = 5 * time.Minute // une position plus ancienne ne dit rien de la vitesse ni de l'arrêt
)

type Alert struct {
	ID     uint32    `json:"id"`
	Device string    `json:"device"`
	Label  string    `json:"label"`
	Kind   string    `json:"kind"`
	Value  int       `json:"value"` // pourcentage, minutes ou km/h selon kind
	Since  time.Time `json:"since"`
	SeenBy string    `json:"seen_by,omitempty"` // vue dans la console : plus de son
}

type anchor struct {
	lat, lon float64
	since    time.Time // arrivée à cet endroit, à l'horloge de Check
	fix      time.Time // position reçue
	got      time.Time // et quand Check l'a vue pour la première fois
}

type Center struct {
	store *store.Store
	hub   *hub.Hub
	where *position.Tracker
	power *battery.Tracker
	log   *slog.Logger
	now   func() time.Time

	mu       sync.Mutex
	alerts   map[string]*Alert // par radio et type
	next     uint32
	online   map[string]time.Time // dernière fois vue en ligne
	anchors  map[string]anchor
	watchers map[chan struct{}]bool
}

func New(st *store.Store, h *hub.Hub, where *position.Tracker, power *battery.Tracker, log *slog.Logger, now func() time.Time) *Center {
	return &Center{
		store: st, hub: h, where: where, power: power, log: log, now: now,
		alerts: map[string]*Alert{}, online: map[string]time.Time{}, anchors: map[string]anchor{}, watchers: map[chan struct{}]bool{},
	}
}

// Check revoit toutes les radios. À appeler toutes les quelques secondes.
func (c *Center) Check() {
	now := c.now()
	rules := c.store.Rules()
	duty := rules.OnDuty(now.Local())
	online := c.hub.Online()
	c.mu.Lock()
	defer c.mu.Unlock()
	changed := false
	keep := map[string]bool{}
	for _, d := range c.store.Devices() {
		if d.Disabled {
			continue
		}
		_, on := online[d.ID]
		if on {
			c.online[d.ID] = now
		}
		var p *position.Position
		if !d.NoLocation {
			p = c.where.Get(d.ID)
		}
		recent := false
		if p != nil {
			a, ok := c.anchors[d.ID]
			if !ok || distance(a.lat, a.lon, p.Lat, p.Lon) > moveRadius {
				a = anchor{lat: p.Lat, lon: p.Lon, since: now}
			}
			if !a.fix.Equal(p.At) {
				a.fix, a.got = p.At, now
			}
			c.anchors[d.ID] = a
			recent = now.Sub(a.got) < fresh
		}
		check := func(kind string, active bool, value int) {
			if !duty || !active {
				return
			}
			key := d.ID + "/" + kind
			keep[key] = true
			if a := c.alerts[key]; a != nil {
				a.Value, a.Label = value, d.Label
				return
			}
			c.next++
			c.alerts[key] = &Alert{ID: c.next, Device: d.ID, Label: d.Label, Kind: kind, Value: value, Since: now.UTC()}
			c.log.Warn("alerte automatique", "radio", d.ID, "nom", d.Label, "type", kind, "valeur", value)
			changed = true
		}
		if b := c.power.Get(d.ID); b != nil && rules.Battery > 0 {
			check(Battery, on && !b.Charging && b.Level <= rules.Battery, b.Level)
		}
		if seen, ok := c.online[d.ID]; ok && rules.Offline > 0 {
			gone := now.Sub(seen)
			check(Offline, !on && gone >= minutes(rules.Offline), int(gone.Minutes()))
		}
		if a, ok := c.anchors[d.ID]; ok && rules.Stop > 0 {
			still := now.Sub(a.since)
			check(Stop, on && recent && still >= minutes(rules.Stop), int(still.Minutes()))
		}
		if recent && rules.Speed > 0 {
			check(Speed, on && p.Speed >= float64(rules.Speed), int(math.Round(p.Speed)))
		}
	}
	for key, a := range c.alerts {
		if !keep[key] {
			delete(c.alerts, key)
			c.log.Info("fin d'alerte automatique", "radio", a.Device, "type", a.Kind)
			changed = true
		}
	}
	if changed {
		c.publish()
	}
}

func minutes(n int) time.Duration { return time.Duration(n) * time.Minute }

// Active donne les alertes en cours, la plus récente d'abord.
func (c *Center) Active() []Alert {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := []Alert{}
	for _, a := range c.alerts {
		out = append(out, *a)
	}
	slices.SortFunc(out, func(a, b Alert) int { return int(b.ID) - int(a.ID) })
	return out
}

// See note qu'une alerte a été vue : la console arrête de sonner pour elle.
func (c *Center) See(id uint32, by string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, a := range c.alerts {
		if a.ID == id {
			if a.SeenBy == "" {
				a.SeenBy = by
				c.publish()
			}
			return nil
		}
	}
	return store.ErrNotFound
}

// Watch prévient à chaque alerte levée, vue ou finie, jusqu'à l'appel de stop.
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
		default:
		}
	}
}

// distance en mètres entre deux points, assez juste pour quelques kilomètres.
func distance(lat1, lon1, lat2, lon2 float64) float64 {
	const earth = 6371e3
	rad := math.Pi / 180
	dLat, dLon := (lat2-lat1)*rad, (lon2-lon1)*rad
	h := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * earth * math.Asin(math.Sqrt(h))
}
