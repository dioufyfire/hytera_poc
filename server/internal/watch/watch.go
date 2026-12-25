// Package watch lève les alertes automatiques : batterie faible, radio hors ligne, arrêt prolongé,
// vitesse excessive, entrée dans une zone interdite et sortie d'un site. Une alerte disparaît d'elle-même quand la cause cesse.
//
// Les alertes en cours ne sont pas gardées : après un redémarrage, les radios hors ligne ne sont plus
// connues tant qu'elles n'ont pas été revues en ligne. Les alertes finies sont ajoutées à un fichier,
// pour les rapports.
package watch

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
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
	ZoneIn  = "zone_in"  // dans une zone interdite
	ZoneOut = "zone_out" // hors de son site
)

const (
	moveRadius = 100              // mètres : en deçà, la radio n'a pas bougé (précision du GPS)
	fresh      = 5 * time.Minute  // une position plus ancienne ne dit rien de la vitesse ni de l'arrêt
	vague      = 100              // mètres : une position moins précise ne place pas la radio dans une zone
	follow     = 20 * time.Minute // au-delà, deux relevés de Wi-Fi ne se suivent plus ; sans GPS il en vient un toutes les 6 minutes
)

type Alert struct {
	ID     uint32    `json:"id"`
	Device string    `json:"device"`
	Label  string    `json:"label"`
	Kind   string    `json:"kind"`
	Value  int       `json:"value"`          // pourcentage, minutes ou km/h selon kind
	Zone   string    `json:"zone,omitempty"` // nom de la zone, pour zone_in et zone_out
	Since  time.Time `json:"since"`
	SeenBy string    `json:"seen_by,omitempty"` // vue dans la console : plus de son
	SeenAt time.Time `json:"seen_at,omitzero"`
	Ended  time.Time `json:"ended,omitzero"` // dans les rapports seulement
}

type anchor struct {
	lat, lon float64
	since    time.Time // arrivée à cet endroit, à l'horloge de Check
	fix      time.Time // position reçue
	got      time.Time // et quand Check l'a vue pour la première fois
}

// around garde les deux derniers relevés d'une radio située par les Wi-Fi que nos radios ont appris.
type around struct {
	last, before *position.Position
	got          time.Time // quand Check a vu le dernier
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
	arounds  map[string]around
	watchers map[chan struct{}]bool
	past     string // fichier des alertes finies, vide : aucun
}

// Record ajoute désormais chaque alerte finie au fichier path, une ligne JSON par alerte.
func (c *Center) Record(path string) { c.past = path }

func New(st *store.Store, h *hub.Hub, where *position.Tracker, power *battery.Tracker, log *slog.Logger, now func() time.Time) *Center {
	return &Center{
		store: st, hub: h, where: where, power: power, log: log, now: now,
		alerts: map[string]*Alert{}, online: map[string]time.Time{}, anchors: map[string]anchor{}, arounds: map[string]around{}, watchers: map[chan struct{}]bool{},
	}
}

// Check revoit toutes les radios. À appeler toutes les quelques secondes.
func (c *Center) Check() {
	now := c.now()
	rules := c.store.Rules()
	zones := c.store.Zones()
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
		wifi, wifiRecent := c.around(d.ID, p, now)
		if p != nil && p.Source != "" {
			// Trop incertaine pour la vitesse et l'arrêt. Une position de Google ne sert pas non plus aux zones :
			// ses conditions interdisent de tirer un contenu de ses réponses, sans dire si une alerte en est un.
			p = nil
		}
		recent := false
		if p != nil {
			a, ok := c.anchors[d.ID]
			if !ok || position.Meters(a.lat, a.lon, p.Lat, p.Lon) > moveRadius {
				a = anchor{lat: p.Lat, lon: p.Lon, since: now}
			}
			if !a.fix.Equal(p.At) {
				a.fix, a.got = p.At, now
			}
			c.anchors[d.ID] = a
			recent = now.Sub(a.got) < fresh
		}
		raise := func(key, kind, zone string, active bool, value int) {
			if !duty || !active {
				return
			}
			keep[key] = true
			if a := c.alerts[key]; a != nil {
				a.Value, a.Label, a.Zone = value, d.Label, zone
				return
			}
			c.next++
			c.alerts[key] = &Alert{ID: c.next, Device: d.ID, Label: d.Label, Kind: kind, Value: value, Zone: zone, Since: now.UTC()}
			c.log.Warn("alerte automatique", "radio", d.ID, "nom", d.Label, "type", kind, "valeur", value, "zone", zone)
			changed = true
		}
		check := func(kind string, active bool, value int) { raise(d.ID+"/"+kind, kind, "", active, value) }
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
		precise := recent && p.Accuracy <= vague
		if on && (precise || wifiRecent) {
			for _, z := range zones {
				if !z.Concerns(d) {
					continue
				}
				kind := ZoneIn
				if z.Kind == store.Site {
					kind = ZoneOut
				}
				key := fmt.Sprintf("%s/%s/%d", d.ID, kind, z.ID)
				if precise {
					raise(key, kind, z.Name, z.Contains(p.Lat, p.Lon) == (kind == ZoneIn), 0)
				} else if active, sure := wifi.breaks(z); sure {
					raise(key, kind, z.Name, active, 0)
				} else if c.alerts[key] != nil {
					keep[key] = true
				}
			}
		} else if on { // position douteuse un moment : les alertes de zone restent comme elles sont
			for key, a := range c.alerts {
				if a.Device == d.ID && (a.Kind == ZoneIn || a.Kind == ZoneOut) {
					keep[key] = true
				}
			}
		}
	}
	for key, a := range c.alerts {
		if !keep[key] {
			delete(c.alerts, key)
			ended := *a
			ended.Ended = now.UTC()
			c.write(ended)
			c.log.Info("fin d'alerte automatique", "radio", a.Device, "type", a.Kind)
			changed = true
		}
	}
	if changed {
		c.publish()
	}
}

// around ajoute aux relevés de la radio sa position p, si elle vient des Wi-Fi appris et qu'elle est nouvelle.
// Renvoie faux si le dernier relevé est ancien. Toute autre position fait repartir de zéro.
func (c *Center) around(device string, p *position.Position, now time.Time) (around, bool) {
	if p == nil || p.Source != position.Wifi || p.Accuracy > vague {
		delete(c.arounds, device)
		return around{}, false
	}
	a := c.arounds[device]
	if a.last == nil || latest(p).After(latest(a.last)) {
		a = around{last: p, before: a.last, got: now}
		if a.before != nil && latest(p).Sub(latest(a.before)) > follow {
			a.before = nil
		}
		c.arounds[device] = a
	}
	return a, now.Sub(a.got) < fresh
}

// latest est la dernière heure à laquelle la radio était à la position p.
func latest(p *position.Position) time.Time {
	if p.Seen.After(p.At) {
		return p.Seen
	}
	return p.At
}

// breaks dit si la radio enfreint la zone. sure est faux tant que les deux derniers relevés ne le disent pas
// tous les deux : tout le cercle d'incertitude doit être du même côté de la limite. Seule exception, pour le
// retour sur un site : son centre suffit, sinon l'alerte d'un site plus petit que le cercle ne finirait jamais.
func (a around) breaks(z store.Zone) (active, sure bool) {
	if a.last == nil || a.before == nil {
		return false, false
	}
	in := z.Contains(a.last.Lat, a.last.Lon)
	for _, p := range []*position.Position{a.last, a.before} {
		clear := z.Edge(p.Lat, p.Lon) >= p.Accuracy
		if z.Contains(p.Lat, p.Lon) != in || !clear && !(z.Kind == store.Site && in) {
			return false, false
		}
	}
	return in == (z.Kind == store.Forbidden), true
}

func (c *Center) write(a Alert) {
	if c.past == "" {
		return
	}
	raw, _ := json.Marshal(a)
	f, err := os.OpenFile(c.past, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err == nil {
		_, err = f.Write(append(raw, '\n'))
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
	}
	if err != nil {
		c.log.Error("alerte non enregistrée", "err", err)
	}
}

// Between donne les alertes commencées entre from et to : les finies, lues dans le fichier, puis
// celles en cours.
func (c *Center) Between(from, to time.Time) ([]Alert, error) {
	out := []Alert{}
	in := func(a Alert) bool { return !a.Since.Before(from) && a.Since.Before(to) }
	if c.past != "" {
		f, err := os.Open(c.past)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if err == nil {
			scan := bufio.NewScanner(f)
			for scan.Scan() {
				var a Alert
				if json.Unmarshal(scan.Bytes(), &a) == nil && in(a) {
					out = append(out, a)
				}
			}
			err = scan.Err()
			f.Close()
			if err != nil {
				return nil, err
			}
		}
	}
	for _, a := range c.Active() {
		if in(a) {
			out = append(out, a)
		}
	}
	slices.SortStableFunc(out, func(a, b Alert) int { return a.Since.Compare(b.Since) })
	return out, nil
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
				a.SeenBy, a.SeenAt = by, c.now().UTC()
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
