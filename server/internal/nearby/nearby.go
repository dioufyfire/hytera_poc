// Package nearby situe une radio dont le GPS échoue, d'après les Wi-Fi et les antennes qu'elle capte.
//
// La demande au service est payante : elle n'est faite qu'en dernier recours. D'abord, si la radio capte
// toujours la même chose, elle n'a pas bougé. Ensuite, les points d'accès déjà vus pendant que le GPS
// marchait suffisent souvent. Enfin, un plafond par radio et par mois borne la dépense, avec une réserve
// pour les SOS.
package nearby

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/position"
	"github.com/dioufyfire/hytera_poc/server/internal/proto"
	"github.com/dioufyfire/hytera_poc/server/internal/store"
)

const (
	maxWifi  = 15
	maxCells = 7

	maxScanAge  = 5 * time.Minute
	samePlace   = 100.0            // mètres : la dernière position est encore celle du relevé
	coarse      = 200.0            // mètres : position trop vague pour en remplacer une bonne qui reste possible
	recent      = 30 * time.Minute // âge d'une position qu'une position vague ne remplace pas
	cellsWait   = 15 * time.Minute // avec les antennes seules, inutile de demander avant
	callEvery   = 2 * time.Minute  // entre deux demandes d'une radio
	callSOS     = 30 * time.Second
	retryWait   = 5 * time.Minute // après une panne du service
	refusedWait = time.Hour       // après un refus : clé fausse, crédit épuisé
	unknownWait = 24 * time.Hour  // même endroit, inconnu du service
	keepMonths  = 12
)

// Fix est une position, avec son rayon d'incertitude en mètres.
type Fix struct{ Lat, Lon, Accuracy float64 }

// Service situe un relevé. Une erreur n'est pas facturée.
type Service func(ctx context.Context, key string, scan proto.Scan) (Fix, error)

// ErrUnknown : le service ne connaît aucun de ces Wi-Fi ni de ces antennes.
var ErrUnknown = errors.New("endroit inconnu du service")

// refused est une erreur qui durera jusqu'à ce que quelqu'un s'occupe du compte.
type refused string

func (e refused) Error() string { return string(e) }

// Use compte les demandes payantes d'une radio pendant un mois.
type Use struct {
	Calls int `json:"calls"`
	SOS   int `json:"sos,omitempty"` // dont pendant un SOS
}

// Status est montré à l'administrateur.
type Status struct {
	Month  string         `json:"month"`
	Use    map[string]Use `json:"use"`    // demandes du mois par radio
	Places int            `json:"places"` // points d'accès Wi-Fi appris grâce au GPS
	Last   time.Time      `json:"last,omitzero"`
	Error  string         `json:"error,omitempty"` // dernière demande : vide si elle a abouti
}

// seen est le dernier relevé situé d'une radio.
type seen struct {
	scan proto.Scan
	fix  Fix
	at   time.Time
	skip time.Time // si le service n'a rien donné d'utile ici : pas de nouvelle demande avant
}

type Center struct {
	dir     string
	store   *store.Store
	where   *position.Tracker
	service Service
	log     *slog.Logger
	now     func() time.Time

	mu      sync.Mutex
	places  map[string]place          // par adresse MAC
	use     map[string]map[string]Use // par mois puis par radio
	changed bool
	last    map[string]seen
	called  map[string]time.Time
	busy    map[string]bool
	pause   time.Time // pas de demande avant
	lastAt  time.Time
	lastErr string
}

// Open relit ce qui a été appris et dépensé, dans dir. Un fichier absent ou abîmé n'empêche pas de démarrer.
func Open(dir string, st *store.Store, where *position.Tracker, service Service, log *slog.Logger, now func() time.Time) *Center {
	c := &Center{dir: dir, store: st, where: where, service: service, log: log, now: now,
		last: map[string]seen{}, called: map[string]time.Time{}, busy: map[string]bool{}}
	c.load("nearby-wifi.json", &c.places)
	c.load("nearby-use.json", &c.use)
	if c.places == nil {
		c.places = map[string]place{}
	}
	if c.use == nil {
		c.use = map[string]map[string]Use{}
	}
	return c
}

func (c *Center) load(name string, into any) {
	raw, err := os.ReadFile(filepath.Join(c.dir, name))
	if err == nil {
		err = json.Unmarshal(raw, into)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		c.log.Warn("localisation sans GPS : fichier illisible", "fichier", name, "err", err)
	}
}

func (c *Center) write(name string, v any) {
	path := filepath.Join(c.dir, name)
	raw, err := json.Marshal(v)
	if err == nil {
		err = os.WriteFile(path+".tmp", raw, 0o600)
	}
	if err == nil {
		err = os.Rename(path+".tmp", path)
	}
	if err != nil {
		c.log.Error("localisation sans GPS non enregistrée", "fichier", name, "err", err)
	}
}

// Save enregistre les points d'accès appris, s'ils ont changé. Les demandes, elles, sont enregistrées
// tout de suite : un redémarrage ne doit pas faire oublier une dépense.
func (c *Center) Save() {
	c.mu.Lock()
	defer c.mu.Unlock()
	old := c.now().AddDate(0, 0, -position.GoogleDays)
	maps.DeleteFunc(c.last, func(_ string, s seen) bool { return s.at.Before(old) })
	if !c.changed {
		return
	}
	limit := c.now().Add(-forgetAfter).Unix()
	maps.DeleteFunc(c.places, func(_ string, p place) bool { return p.Seen < limit })
	c.write("nearby-wifi.json", c.places)
	c.changed = false
}

// Enabled dit si les radios doivent envoyer ce qu'elles captent.
func (c *Center) Enabled() bool { return c != nil && c.store.Nearby().Enabled }

// Retry oublie le dernier refus du service, après un changement de réglages.
func (c *Center) Retry() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pause = time.Time{}
	c.lastErr = ""
}

func (c *Center) Status() Status {
	if c == nil {
		return Status{Use: map[string]Use{}}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	month := c.month()
	use := maps.Clone(c.use[month])
	if use == nil {
		use = map[string]Use{}
	}
	return Status{month, use, len(c.places), c.lastAt, c.lastErr}
}

func (c *Center) month() string { return c.now().UTC().Format("2006-01") }

// Scan traite un relevé. Il ne bloque pas : la demande au service se fait à part. allowed dit si la radio
// peut être localisée ; il est appelé une deuxième fois avant d'enregistrer la réponse du service.
func (c *Center) Scan(device string, scan proto.Scan, allowed func() bool) {
	if !c.Enabled() || scan.Age < 0 || scan.Age > int(maxScanAge/time.Second) || !allowed() {
		return
	}
	scan = clean(scan)
	now := c.now()
	at := now.Add(-time.Duration(scan.Age) * time.Second)
	sos := slices.ContainsFunc(c.store.Alarms(), func(a store.Alarm) bool { return a.Device == device && a.Active() })

	c.mu.Lock()
	defer c.mu.Unlock()
	if p := scan.Position; p != nil {
		if p.Lat < -90 || p.Lat > 90 || p.Lon < -180 || p.Lon > 180 || p.Accuracy <= 0 || p.Accuracy > learnAccuracy {
			return
		}
		learn(c.places, scan.Wifi, *p, now)
		c.changed = c.changed || len(scan.Wifi) > 0
		c.last[device] = seen{scan: scan, at: now, fix: Fix{p.Lat, p.Lon, p.Accuracy}}
		return
	}
	if len(scan.Wifi) == 0 && len(scan.Cells) == 0 {
		return
	}
	current := c.where.Get(device)
	if current != nil && current.At.After(at) {
		return // position trouvée depuis
	}
	before, known := c.last[device]
	same := known && alike(before.scan, scan)
	if same && before.skip.IsZero() && current != nil &&
		position.Meters(current.Lat, current.Lon, before.fix.Lat, before.fix.Lon) <= samePlace {
		c.where.Confirm(device, at)
		return
	}
	if fix, ok := find(c.places, scan.Wifi); ok {
		c.where.SetNearby(device, fix.Lat, fix.Lon, fix.Accuracy, position.Wifi, at)
		c.last[device] = seen{scan: scan, at: now, fix: fix}
		return
	}
	if same && now.Before(before.skip) {
		return
	}
	if len(scan.Wifi) == 0 && !sos && current != nil && now.Sub(latest(*current)) < cellsWait {
		return
	}
	c.ask(device, scan, at, sos, allowed)
}

// latest est la dernière heure à laquelle la radio était à la position p.
func latest(p position.Position) time.Time {
	if p.Seen.After(p.At) {
		return p.Seen
	}
	return p.At
}

// ask fait une demande au service, si le plafond le permet. À appeler avec le verrou.
func (c *Center) ask(device string, scan proto.Scan, at time.Time, sos bool, allowed func() bool) {
	settings, now, month := c.store.Nearby(), c.now(), c.month()
	wait, limit := callEvery, settings.Monthly
	if sos {
		wait, limit = callSOS, settings.Monthly+settings.Reserve
	}
	if c.busy[device] || now.Before(c.pause) || now.Sub(c.called[device]) < wait || c.use[month][device].Calls >= limit {
		return
	}
	c.busy[device] = true
	c.called[device] = now
	c.count(month, device, sos, 1) // avant la demande : jamais plus que le plafond
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		fix, err := c.service(ctx, settings.Key, scan)
		ok := err == nil && allowed()
		c.mu.Lock()
		defer c.mu.Unlock()
		delete(c.busy, device)
		c.lastAt, c.lastErr = c.now().UTC().Truncate(time.Second), ""
		if err != nil {
			c.count(month, device, sos, -1) // une erreur n'est pas facturée
			c.failed(device, scan, err)
			return
		}
		if !ok {
			return
		}
		if p := c.where.Get(device); p != nil && fix.Accuracy > coarse && p.Accuracy < fix.Accuracy && at.Sub(latest(*p)) < recent &&
			position.Meters(p.Lat, p.Lon, fix.Lat, fix.Lon) <= fix.Accuracy {
			// La dernière position reste possible, et elle est meilleure.
			c.last[device] = seen{scan: scan, at: c.now(), skip: c.now().Add(recent)}
			return
		}
		c.where.SetNearby(device, fix.Lat, fix.Lon, fix.Accuracy, position.Google, at)
		c.last[device] = seen{scan: scan, at: c.now(), fix: fix}
		c.log.Info("position sans GPS", "radio", device, "precision_m", int(fix.Accuracy))
	}()
}

func (c *Center) failed(device string, scan proto.Scan, err error) {
	if errors.Is(err, ErrUnknown) {
		c.last[device] = seen{scan: scan, at: c.now(), skip: c.now().Add(unknownWait)}
		return // réponse normale, pas une panne
	}
	c.lastErr = err.Error()
	wait := retryWait
	var no refused
	if errors.As(err, &no) {
		wait = refusedWait
	}
	c.pause = c.now().Add(wait)
	c.log.Warn("localisation sans GPS", "err", err, "nouvel_essai_min", int(wait.Minutes()))
}

func (c *Center) count(month, device string, sos bool, n int) {
	if c.use[month] == nil {
		c.use[month] = map[string]Use{}
		months := slices.Sorted(maps.Keys(c.use))
		for _, old := range months[:max(0, len(months)-keepMonths)] {
			delete(c.use, old)
		}
	}
	u := c.use[month][device]
	u.Calls += n
	if sos {
		u.SOS += n
	}
	if u.Calls == 0 {
		delete(c.use[month], device)
	} else {
		c.use[month][device] = u
	}
	c.write("nearby-use.json", c.use)
}

// clean écarte ce qui ne situe rien : adresses Wi-Fi tirées au hasard (téléphones), valeurs impossibles.
// Un seul Wi-Fi ne suffit pas à situer une radio, et pourrait être celui d'une personne.
func clean(scan proto.Scan) proto.Scan {
	out := proto.Scan{Age: scan.Age, Position: scan.Position}
	used := map[string]bool{}
	for _, w := range scan.Wifi {
		w.MAC = strings.ToLower(w.MAC)
		if fixedMAC(w.MAC) && !used[w.MAC] && w.DBm >= -120 && w.DBm < 0 {
			used[w.MAC] = true
			out.Wifi = append(out.Wifi, w)
		}
	}
	slices.SortStableFunc(out.Wifi, func(a, b proto.Wifi) int { return b.DBm - a.DBm })
	out.Wifi = out.Wifi[:min(len(out.Wifi), maxWifi)]
	if len(out.Wifi) < 2 {
		out.Wifi = nil
	}
	for _, c := range scan.Cells {
		if !slices.Contains([]string{"gsm", "umts", "lte"}, c.Radio) || c.MCC < 1 || c.MCC > 999 || c.MNC < 0 || c.MNC > 999 ||
			c.LAC < 0 || c.LAC > 0xffff || c.CID < 1 || c.CID > 0xfffffff || len(out.Cells) == maxCells {
			continue
		}
		if c.DBm < -150 || c.DBm > 0 {
			c.DBm = 0
		}
		out.Cells = append(out.Cells, c)
	}
	return out
}

// fixedMAC dit si une adresse est celle d'un fabricant : 6 octets, ni de groupe, ni locale.
func fixedMAC(mac string) bool {
	if len(mac) != 17 {
		return false
	}
	for i, r := range mac {
		if i%3 == 2 {
			if r != ':' {
				return false
			}
		} else if !strings.ContainsRune("0123456789abcdef", r) {
			return false
		}
	}
	return strings.ContainsRune("048c", rune(mac[1])) && !strings.HasPrefix(mac, "00:00:5e:00:")
}

// alike dit si deux relevés viennent du même endroit : au moins la moitié des Wi-Fi en commun, ou la même
// antenne quand aucun des deux n'a de Wi-Fi. Avec les Wi-Fi d'un seul côté, impossible à dire.
func alike(a, b proto.Scan) bool {
	if len(a.Wifi) == 0 && len(b.Wifi) == 0 {
		if len(a.Cells) == 0 || len(b.Cells) == 0 || a.Position != nil {
			return false // une antenne porte trop loin pour confirmer une position GPS
		}
		x, y := a.Cells[0], b.Cells[0]
		x.DBm, y.DBm = 0, 0
		return x == y
	}
	common := 0
	for _, w := range b.Wifi {
		if slices.ContainsFunc(a.Wifi, func(o proto.Wifi) bool { return o.MAC == w.MAC }) {
			common++
		}
	}
	return common >= 2 && 2*common >= min(len(a.Wifi), len(b.Wifi))
}
