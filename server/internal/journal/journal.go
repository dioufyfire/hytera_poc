// Package journal garde en mémoire les dernières lignes du journal du serveur, pour la console.
// Le journal complet reste celui de la sortie standard.
package journal

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	size     = 5000 // lignes gardées
	maxValue = 300  // octets par valeur, car certaines viennent du réseau
)

type Field struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type Line struct {
	ID     int64     `json:"id"`
	At     time.Time `json:"at"`
	Level  string    `json:"level"` // INFO, WARN ou ERROR
	Text   string    `json:"text"`
	Fields []Field   `json:"fields"`
}

// Journal peut être lu pendant que le serveur écrit.
type Journal struct {
	mu    sync.Mutex
	next  int64
	lines []Line // anneau : la ligne n est en n % size
}

func New() *Journal { return &Journal{} }

func (j *Journal) add(l Line) {
	j.mu.Lock()
	defer j.mu.Unlock()
	l.ID = j.next + 1
	if len(j.lines) < size {
		j.lines = append(j.lines, l)
	} else {
		j.lines[j.next%size] = l
	}
	j.next++
}

// After renvoie les lignes plus récentes que id, de la plus ancienne à la plus récente, limit au plus.
// S'il y en a davantage, ce sont les dernières.
func (j *Journal) After(id int64, limit int) []Line {
	j.mu.Lock()
	defer j.mu.Unlock()
	if id > j.next { // le serveur a redémarré depuis
		id = 0
	}
	first := max(id, j.next-int64(len(j.lines)), j.next-int64(limit))
	out := make([]Line, 0, j.next-first)
	for n := first; n < j.next; n++ {
		out = append(out, j.lines[n%size])
	}
	return out
}

// Handler écrit chaque ligne dans le journal, puis la passe à next.
func (j *Journal) Handler(next slog.Handler) slog.Handler { return &handler{journal: j, next: next} }

type handler struct {
	journal *Journal
	next    slog.Handler
	group   string // préfixe des champs
	fields  []Field
}

func (h *handler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *handler) Handle(ctx context.Context, r slog.Record) error {
	l := Line{At: r.Time.UTC(), Level: r.Level.String(), Text: r.Message, Fields: slices.Clone(h.fields)}
	if l.Fields == nil {
		l.Fields = []Field{}
	}
	r.Attrs(func(a slog.Attr) bool {
		l.Fields = append(l.Fields, h.field(a))
		return true
	})
	h.journal.add(l)
	return h.next.Handle(ctx, r)
}

func (h *handler) field(a slog.Attr) Field {
	value := a.Value.Resolve().String()
	return Field{h.group + a.Key, strings.ToValidUTF8(value[:min(len(value), maxValue)], "?")}
}

func (h *handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	next := *h
	next.next = h.next.WithAttrs(attrs)
	next.fields = slices.Clone(h.fields)
	for _, a := range attrs {
		next.fields = append(next.fields, h.field(a))
	}
	return &next
}

func (h *handler) WithGroup(name string) slog.Handler {
	next := *h
	next.next = h.next.WithGroup(name)
	next.group += name + "."
	return &next
}
