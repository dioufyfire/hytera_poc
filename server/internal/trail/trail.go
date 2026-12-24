// Package trail garde les trajets des radios pour les rejouer : un fichier par jour, une ligne JSON par
// position reçue. Effacer les jours trop anciens suffit à respecter la durée de conservation de l'historique.
package trail

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/position"
)

const (
	dayFormat = "2006-01-02"
	MaxSpan   = 7 * 24 * time.Hour // le plus long trajet demandé d'un coup
	MaxPoints = 50_000
)

// line est une position sur le disque, avec des noms courts : il y en a des dizaines de milliers par jour.
type line struct {
	Device   string  `json:"d"`
	At       int64   `json:"t"` // secondes depuis 1970
	Lat      float64 `json:"la"`
	Lon      float64 `json:"lo"`
	Accuracy float64 `json:"a"`
	Speed    float64 `json:"s,omitempty"`
	Source   string  `json:"o,omitempty"`
}

// Point est une position d'un trajet.
type Point struct {
	Lat      float64   `json:"lat"`
	Lon      float64   `json:"lon"`
	Accuracy float64   `json:"accuracy"`
	Speed    float64   `json:"speed,omitempty"`
	At       time.Time `json:"at"`
	Source   string    `json:"source,omitempty"` // vide : GPS
}

// Log implémente position.Recorder.
type Log struct {
	dir  string
	days func() int // durée de conservation, celle de l'historique
	log  *slog.Logger
	done map[string]bool // jours dont les positions de Google sont déjà effacées
	mu   sync.Mutex      // une écriture à la fois : les lignes ne se mélangent pas
}

var _ position.Recorder = (*Log)(nil)

func Open(dir string, days func() int, log *slog.Logger) (*Log, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &Log{dir: dir, days: days, log: log, done: map[string]bool{}}, nil
}

func round(v float64, n float64) float64 { return math.Round(v*n) / n }

// Add ajoute une position au jour où elle a été mesurée.
func (l *Log) Add(device string, p position.Position) {
	raw, _ := json.Marshal(line{device, p.At.Unix(), round(p.Lat, 1e6), round(p.Lon, 1e6), math.Round(p.Accuracy), math.Round(p.Speed), p.Source})
	l.mu.Lock()
	defer l.mu.Unlock()
	f, err := os.OpenFile(l.path(p.At), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err == nil {
		_, err = f.Write(append(raw, '\n'))
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
	}
	if err != nil {
		l.log.Error("trajet non enregistré", "radio", device, "err", err)
	}
}

func (l *Log) path(t time.Time) string {
	return filepath.Join(l.dir, t.UTC().Format(dayFormat)+".jsonl")
}

// ErrSpan : période vide, ou trop longue.
var ErrSpan = errors.New("période invalide")

// Points renvoie le trajet d'une radio entre from et to, dans l'ordre, sans les doublons envoyés à une
// reconnexion. Au-delà de MaxPoints, il est allégé en gardant un point sur deux, puis sur trois…
func (l *Log) Points(device string, from, to time.Time) ([]Point, error) {
	if !from.Before(to) || to.Sub(from) > MaxSpan {
		return nil, ErrSpan
	}
	var out []Point
	name := quote(device)
	for day := from.UTC().Truncate(24 * time.Hour); !day.After(to); day = day.Add(24 * time.Hour) {
		f, err := os.Open(l.path(day))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		scan := bufio.NewScanner(f)
		for scan.Scan() {
			if !strings.Contains(scan.Text(), name) { // évite de décoder les lignes des autres radios
				continue
			}
			var p line
			if json.Unmarshal(scan.Bytes(), &p) != nil || p.Device != device {
				continue
			}
			at := time.Unix(p.At, 0).UTC()
			if at.Before(from) || at.After(to) {
				continue
			}
			out = append(out, Point{p.Lat, p.Lon, p.Accuracy, p.Speed, at, p.Source})
		}
		err = scan.Err()
		f.Close()
		if err != nil {
			return nil, err
		}
	}
	slices.SortStableFunc(out, func(a, b Point) int { return a.At.Compare(b.At) })
	out = slices.CompactFunc(out, func(a, b Point) bool { return a.At.Equal(b.At) })
	if n := len(out); n > MaxPoints {
		step := (n + MaxPoints - 1) / MaxPoints
		light := make([]Point, 0, n/step+1)
		for i := 0; i < n; i += step {
			light = append(light, out[i])
		}
		out = append(light, out[n-1]) // garder l'arrivée
	}
	return out, nil
}

func quote(s string) string {
	raw, _ := json.Marshal(s)
	return string(raw)
}

// Purge efface les jours plus anciens que la durée de conservation, et dans les autres les positions de
// Google arrivées au bout de la leur.
func (l *Log) Purge() {
	limit := time.Now().UTC().AddDate(0, 0, -l.days()).Format(dayFormat)
	google := time.Now().UTC().AddDate(0, 0, -position.GoogleDays).Format(dayFormat)
	entries, err := os.ReadDir(l.dir)
	if err != nil {
		l.log.Error("trajets illisibles", "err", err)
		return
	}
	for _, e := range entries {
		day, ok := strings.CutSuffix(e.Name(), ".jsonl")
		if !ok || len(day) != len(dayFormat) {
			continue
		}
		if day >= limit {
			if day <= google && !l.done[day] {
				if err := l.dropGoogle(filepath.Join(l.dir, e.Name())); err != nil {
					l.log.Error("positions de Google non effacées", "jour", day, "err", err)
				} else {
					l.done[day] = true
				}
			}
			continue
		}
		if err := os.Remove(filepath.Join(l.dir, e.Name())); err != nil {
			l.log.Error("trajets non effacés", "jour", day, "err", err)
			continue
		}
		l.log.Info("trajets effacés", "jour", day)
	}
}

// dropGoogle réécrit un jour sans les positions de Google, s'il y en a.
func (l *Log) dropGoogle(path string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var keep []byte
	for text := range bytes.Lines(raw) {
		var p line
		if json.Unmarshal(text, &p) == nil && p.Source == position.Google {
			continue
		}
		keep = append(keep, text...)
	}
	if len(keep) == len(raw) {
		return nil
	}
	if err := os.WriteFile(path+".tmp", keep, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// Distances renvoie le chemin parcouru par chaque radio, en mètres, jour par jour de from à to compris
// (en temps universel). Le trajet d'une nuit est coupé à minuit, ce qui change très peu le total.
func (l *Log) Distances(from, to time.Time) (map[string]float64, error) {
	out := map[string]float64{}
	for day := from.UTC().Truncate(24 * time.Hour); !day.After(to); day = day.Add(24 * time.Hour) {
		f, err := os.Open(l.path(day))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		trips := map[string][]Point{}
		scan := bufio.NewScanner(f)
		for scan.Scan() {
			var p line
			if json.Unmarshal(scan.Bytes(), &p) == nil {
				trips[p.Device] = append(trips[p.Device], Point{p.Lat, p.Lon, p.Accuracy, p.Speed, time.Unix(p.At, 0), p.Source})
			}
		}
		err = scan.Err()
		f.Close()
		if err != nil {
			return nil, err
		}
		for device, points := range trips {
			slices.SortStableFunc(points, func(a, b Point) int { return a.At.Compare(b.At) })
			out[device] += Distance(points)
		}
	}
	return out, nil
}

// Distance renvoie la longueur d'un trajet en mètres, sans les points trop imprécis, ou déduits des Wi-Fi
// et des antennes, qui le feraient zigzaguer.
func Distance(points []Point) float64 {
	var total float64
	var last *Point
	for i := range points {
		p := &points[i]
		if p.Accuracy > 100 || p.Source != "" {
			continue
		}
		if last != nil {
			total += position.Meters(last.Lat, last.Lon, p.Lat, p.Lon)
		}
		last = p
	}
	return total
}
