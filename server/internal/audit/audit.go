// Package audit garde la trace durable de ce que font les comptes de la console : connexions, écoutes,
// consultations de trajets, rapports et changements de réglages. C'est la preuve de qui a consulté quoi,
// demandée par les clients et par la CDP. Un fichier par mois, gardé un an puis effacé.
package audit

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	Months    = 12 // mois gardés en plus du mois en cours
	maxTarget = 300
	monthFile = "2006-01"
)

type Entry struct {
	At     time.Time `json:"at"`
	User   string    `json:"user"`
	Action string    `json:"action"`
	Target string    `json:"target,omitempty"`
	Addr   string    `json:"addr,omitempty"` // adresse IP du navigateur
}

// Log peut être utilisé par plusieurs goroutines.
type Log struct {
	dir string
	log *slog.Logger
	now func() time.Time

	mu sync.Mutex
}

func Open(dir string, log *slog.Logger) (*Log, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &Log{dir: dir, log: log, now: time.Now}, nil
}

// Add écrit une ligne tout de suite sur le disque. Une ligne perdue ne bloque pas la console, mais se voit
// dans le journal du serveur.
func (l *Log) Add(user, action string, target any, addr string) {
	e := Entry{At: l.now().UTC(), User: user, Action: action, Target: describe(target), Addr: addr}
	raw, err := json.Marshal(e)
	if err == nil {
		err = l.append(e.At, append(raw, '\n'))
	}
	if err != nil {
		l.log.Error("journal des accès non écrit", "admin", user, "action", action, "err", err)
	}
}

func (l *Log) append(at time.Time, raw []byte) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	f, err := os.OpenFile(l.path(at), os.O_CREATE|os.O_APPEND|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	// Une ligne coupée par un arrêt brutal est terminée, pour ne pas abîmer celle-ci.
	last := make([]byte, 1)
	if info, statErr := f.Stat(); statErr == nil && info.Size() > 0 {
		if _, readErr := f.ReadAt(last, info.Size()-1); readErr == nil && last[0] != '\n' {
			raw = append([]byte{'\n'}, raw...)
		}
	}
	_, err = f.Write(raw)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}

func (l *Log) path(at time.Time) string {
	return filepath.Join(l.dir, at.UTC().Format(monthFile)+".jsonl")
}

// describe met la cible en texte court : un nom, un numéro, ou des réglages en JSON.
func describe(target any) string {
	var s string
	switch v := target.(type) {
	case nil:
	case string:
		s = v
	case fmt.Stringer:
		s = v.String()
	case int, int64, uint16, uint32:
		s = fmt.Sprint(v)
	default:
		raw, err := json.Marshal(v)
		if err != nil {
			s = fmt.Sprint(v)
		} else {
			s = string(raw)
		}
	}
	s = strings.ToValidUTF8(s, "?")
	if len(s) > maxTarget {
		s = strings.ToValidUTF8(s[:maxTarget], "") + "…"
	}
	return s
}

type Filter struct {
	From, To time.Time // To exclu
	User     string    // vide : tous les comptes
	Text     string    // contenu dans l'action ou la cible, sans tenir compte des majuscules
	Limit    int
}

// ErrSpan : la période demandée dépasse ce qui est gardé.
var ErrSpan = errors.New("période trop longue")

// List renvoie les lignes de la période, de la plus récente à la plus ancienne, Limit au plus.
// more dit s'il y en avait d'autres.
func (l *Log) List(f Filter) (out []Entry, more bool, err error) {
	if !f.To.After(f.From) || f.To.Sub(f.From) > (Months+1)*31*24*time.Hour {
		return nil, false, ErrSpan
	}
	text := strings.ToLower(strings.TrimSpace(f.Text))
	out = []Entry{}
	first := time.Date(f.From.Year(), f.From.Month(), 1, 0, 0, 0, 0, time.UTC)
	for month := time.Date(f.To.Year(), f.To.Month(), 1, 0, 0, 0, 0, time.UTC); !month.Before(first); month = month.AddDate(0, -1, 0) {
		entries, err := l.read(month)
		if err != nil {
			return nil, false, err
		}
		for _, e := range slices.Backward(entries) {
			if e.At.Before(f.From) || !e.At.Before(f.To) || f.User != "" && e.User != f.User {
				continue
			}
			if text != "" && !strings.Contains(strings.ToLower(e.Action+" "+e.Target+" "+e.Addr), text) {
				continue
			}
			if f.Limit > 0 && len(out) == f.Limit {
				return out, true, nil
			}
			out = append(out, e)
		}
	}
	return out, false, nil
}

// read lit un mois, de la ligne la plus ancienne à la plus récente. Une ligne abîmée (arrêt pendant
// l'écriture) est sautée.
func (l *Log) read(month time.Time) ([]Entry, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	f, err := os.Open(l.path(month))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Entry
	scan := bufio.NewScanner(f)
	scan.Buffer(make([]byte, 0, 4096), 64<<10)
	for scan.Scan() {
		var e Entry
		if json.Unmarshal(scan.Bytes(), &e) == nil {
			out = append(out, e)
		}
	}
	return out, scan.Err()
}

// Purge efface les mois de plus d'un an.
func (l *Log) Purge() {
	now := l.now().UTC()
	limit := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -Months, 0).Format(monthFile)
	entries, err := os.ReadDir(l.dir)
	if err != nil {
		l.log.Error("journal des accès illisible", "err", err)
		return
	}
	for _, e := range entries {
		month, ok := strings.CutSuffix(e.Name(), ".jsonl")
		if _, err := time.Parse(monthFile, month); !ok || err != nil || month >= limit {
			continue
		}
		l.mu.Lock()
		err := os.Remove(filepath.Join(l.dir, e.Name()))
		l.mu.Unlock()
		if err != nil {
			l.log.Error("journal des accès non effacé", "mois", month, "err", err)
			continue
		}
		l.log.Info("journal des accès effacé", "mois", month)
	}
}
