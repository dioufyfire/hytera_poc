// Package stats compte chaque jour les communications et les données consommées par chaque radio.
//
// Les données sont une estimation : la taille des messages, plus ce que le réseau ajoute autour. L'opérateur
// mobile compte parfois autrement, par exemple en arrondissant.
package stats

import (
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

	"github.com/dioufyfire/hytera_poc/server/internal/hub"
	"github.com/dioufyfire/hytera_poc/server/internal/proto"
)

const (
	Console = "console" // remplace les numéros de série des consoles, un par onglet
	Private = 0x8000    // appels privés, à la place du groupe

	keptDays  = 400
	dayFormat = "2006-01-02"
	frameMs   = 60
)

// Coût du réseau en octets autour de chaque envoi.
const (
	UDPOverhead = 28   // IP et UDP
	WSOverhead  = 80   // IP, TCP, TLS et WebSocket
	WSAck       = 52   // accusé de réception TCP, dans l'autre sens
	ConnectUp   = 1500 // ouverture d'une connexion sécurisée
	ConnectDown = 5000
)

// Count additionne l'activité d'une radio dans un groupe. Le groupe 0 compte la liaison elle-même :
// maintien de la connexion, positions et messages.
type Count struct {
	Talks int   `json:"talks"` // prises de parole
	Ms    int64 `json:"ms"`    // durée de parole
	Calls int   `json:"calls"` // appels privés passés
	Up    int64 `json:"up"`    // octets envoyés par la radio
	Down  int64 `json:"down"`  // octets reçus par la radio
}

func (c *Count) add(o Count) {
	c.Talks += o.Talks
	c.Ms += o.Ms
	c.Calls += o.Calls
	c.Up += o.Up
	c.Down += o.Down
}

type Row struct {
	Device string `json:"device"`
	Group  uint16 `json:"group"`
	Count
}

type Day struct {
	Day string `json:"day"`
	Count
}

type Report struct {
	Rows []Row `json:"rows"` // par radio et par groupe, sur toute la période
	Days []Day `json:"days"` // par jour, du plus ancien au plus récent, jours vides compris
}

type key struct {
	device string
	group  uint16
}

type talk struct {
	key    key
	frames int64
}

// Counter garde le jour en cours en mémoire et l'enregistre de temps en temps, dans un fichier par jour.
type Counter struct {
	dir string
	log *slog.Logger
	now func() time.Time

	mu      sync.Mutex
	day     string
	today   map[key]*Count
	changed bool
	ended   map[string][]Row // jours finis, pas encore enregistrés
	talks   map[uint64]*talk

	writing sync.Mutex // un seul enregistrement à la fois
}

var _ hub.Recorder = (*Counter)(nil)

// Open relit le jour en cours. Un fichier abîmé n'empêche pas de démarrer.
func Open(dir string, log *slog.Logger) (*Counter, error) { return open(dir, log, time.Now) }

func open(dir string, log *slog.Logger, now func() time.Time) (*Counter, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	c := &Counter{dir: dir, log: log, now: now, ended: map[string][]Row{}, talks: map[uint64]*talk{}}
	c.day = c.date()
	c.today = map[key]*Count{}
	for _, r := range c.load(c.day) {
		n := r.Count
		c.today[key{r.Device, r.Group}] = &n
	}
	c.purge()
	return c, nil
}

func (c *Counter) date() string { return c.now().UTC().Format(dayFormat) }

func (c *Counter) file(day string) string { return filepath.Join(c.dir, day+".json") }

func (c *Counter) load(day string) (rows []Row) {
	raw, err := os.ReadFile(c.file(day))
	if err == nil {
		err = json.Unmarshal(raw, &rows)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		c.log.Warn("statistiques illisibles", "jour", day, "err", err)
	}
	return rows
}

// at donne le compteur à augmenter. À appeler avec le verrou.
func (c *Counter) at(k key) *Count {
	if day := c.date(); day != c.day {
		c.ended[c.day] = c.rows()
		c.day, c.today = day, map[key]*Count{}
	}
	c.changed = true
	n := c.today[k]
	if n == nil {
		n = &Count{}
		c.today[k] = n
	}
	return n
}

// Data compte des octets échangés avec une radio, voix d'un groupe ou liaison (groupe 0).
func (c *Counter) Data(device string, group uint16, up, down int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := c.at(key{device, channel(group)})
	n.Up += int64(up)
	n.Down += int64(down)
}

func channel(group uint16) uint16 { return min(group, Private) }

func name(device string) string {
	if strings.HasPrefix(device, "console:") {
		return Console
	}
	return device
}

func (c *Counter) TalkStarted(t hub.Talk) {
	k := key{name(t.From.Device), t.Group}
	if t.To != nil {
		k.group = Private
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.talks[t.ID] = &talk{key: k}
}

func (c *Counter) TalkFrame(id uint64, _ proto.Frame) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if t := c.talks[id]; t != nil {
		t.frames++
	}
}

func (c *Counter) TalkEnded(id uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := c.talks[id]
	delete(c.talks, id)
	if t == nil || t.frames == 0 { // PTT appuyé sans parler
		return
	}
	n := c.at(t.key)
	n.Talks++
	n.Ms += t.frames * frameMs
}

func (c *Counter) CallEnded(call hub.Call) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at(key{name(call.From.Device), Private}).Calls++
}

// Save enregistre ce qui a changé. L'écriture se fait sans le verrou des compteurs : un disque lent
// retarderait sinon la voix.
func (c *Counter) Save() {
	c.writing.Lock()
	defer c.writing.Unlock()
	c.mu.Lock()
	todo := maps.Clone(c.ended)
	if c.changed {
		todo[c.day] = c.rows()
	}
	c.changed = false
	c.mu.Unlock()
	for day, rows := range todo {
		raw, _ := json.Marshal(rows) // ne contient que des types simples
		tmp := c.file(day) + ".tmp"
		err := os.WriteFile(tmp, raw, 0o600)
		if err == nil {
			err = os.Rename(tmp, c.file(day))
		}
		c.mu.Lock()
		if err != nil {
			c.log.Error("statistiques non enregistrées", "jour", day, "err", err)
			c.changed = c.changed || day == c.day
		} else {
			delete(c.ended, day)
		}
		c.mu.Unlock()
	}
}

func (c *Counter) rows() []Row {
	out := []Row{}
	for k, n := range c.today {
		out = append(out, Row{k.device, k.group, *n})
	}
	return out
}

func (c *Counter) purge() {
	limit := c.now().UTC().AddDate(0, 0, -keptDays).Format(dayFormat)
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		c.log.Error("statistiques illisibles", "err", err)
	}
	for _, e := range entries {
		day, ok := strings.CutSuffix(e.Name(), ".json")
		if _, err := time.Parse(dayFormat, day); ok && err == nil && day < limit {
			if err := os.Remove(c.file(day)); err != nil {
				c.log.Error("statistiques non effacées", "jour", day, "err", err)
			}
		}
	}
}

// Report additionne les derniers jours, aujourd'hui compris, pour un groupe ou pour tous (0). Les jours
// sont en temps universel.
func (c *Counter) Report(days int, group uint16) Report {
	end, _ := time.Parse(dayFormat, c.date())
	return c.Between(end.AddDate(0, 0, 1-days), end, group)
}

// Between additionne les jours de first à last compris, au format de time.Parse en temps universel.
func (c *Counter) Between(first, last time.Time, group uint16) Report {
	total := map[key]*Count{}
	out := Report{Rows: []Row{}, Days: []Day{}}
	c.mu.Lock()
	known := maps.Clone(c.ended)
	known[c.day] = c.rows()
	c.mu.Unlock()
	for day := first.UTC().Truncate(24 * time.Hour); !day.After(last); day = day.AddDate(0, 0, 1) {
		d := Day{Day: day.Format(dayFormat)}
		found, ok := known[d.Day]
		if !ok {
			found = c.load(d.Day)
		}
		for _, r := range found {
			if group != 0 && r.Group != group {
				continue
			}
			d.add(r.Count)
			k := key{r.Device, r.Group}
			if total[k] == nil {
				total[k] = &Count{}
			}
			total[k].add(r.Count)
		}
		out.Days = append(out.Days, d)
	}
	for k, n := range total {
		out.Rows = append(out.Rows, Row{k.device, k.group, *n})
	}
	slices.SortFunc(out.Rows, func(a, b Row) int {
		if a.Device != b.Device {
			return strings.Compare(a.Device, b.Device)
		}
		return int(a.Group) - int(b.Group)
	})
	return out
}
