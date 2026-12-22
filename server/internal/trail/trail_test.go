package trail

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/position"
)

func open(t *testing.T, days int) *Log {
	l, err := Open(t.TempDir(), func() int { return days }, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestTrajet(t *testing.T) {
	l := open(t, 30)
	start := time.Date(2026, 12, 14, 23, 58, 0, 0, time.UTC)
	for i := range 4 { // passe minuit : deux fichiers
		l.Add("A", position.Position{Lat: 14.7 + float64(i)*0.001, Lon: -17.4, Accuracy: 5, Speed: 20, At: start.Add(time.Duration(i) * time.Minute)})
		l.Add("B", position.Position{Lat: 1, Lon: 1, Accuracy: 5, At: start.Add(time.Duration(i) * time.Minute)})
	}
	l.Add("A", position.Position{Lat: 14.701, Lon: -17.4, Accuracy: 5, At: start.Add(time.Minute)}) // renvoyée à une reconnexion
	l.Add("A", position.Position{Lat: 14.7, Lon: -17.4, Accuracy: 5, At: start.Add(-time.Minute)})  // arrivée en retard

	got, err := l.Points("A", start, start.Add(3*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 || !got[0].At.Equal(start) || got[3].Lat != 14.703 || got[0].Speed != 20 {
		t.Fatalf("trajet : %+v", got)
	}
	if d := Distance(got); d < 320 || d > 350 { // 3 fois 0,001 degré de latitude, environ 111 m
		t.Fatalf("distance : %.0f m", d)
	}
	if got, _ := l.Points("A", start.Add(-time.Hour), start); len(got) != 2 {
		t.Fatalf("avant minuit : %+v", got)
	}
	if _, err := l.Points("A", start, start.Add(8*24*time.Hour)); err != ErrSpan {
		t.Fatalf("période trop longue acceptée : %v", err)
	}
	if got, _ := l.Points("C", start, start.Add(time.Hour)); len(got) != 0 {
		t.Fatalf("radio inconnue : %+v", got)
	}
}

func TestEffacerLesVieuxJours(t *testing.T) {
	l := open(t, 2)
	now := time.Now().UTC()
	l.Add("A", position.Position{Lat: 1, Lon: 1, At: now.AddDate(0, 0, -5)})
	l.Add("A", position.Position{Lat: 1, Lon: 1, At: now})
	os.WriteFile(filepath.Join(l.dir, "notes.txt"), nil, 0o600)
	l.Purge()
	files, _ := os.ReadDir(l.dir)
	if len(files) != 2 { // aujourd'hui et notes.txt
		t.Fatalf("fichiers restants : %v", files)
	}
}

func TestEffacerLesPositionsDeGoogle(t *testing.T) {
	l := open(t, 90)
	old, late := time.Now().UTC().AddDate(0, 0, -40), time.Now().UTC().AddDate(0, 0, -10)
	for _, at := range []time.Time{old, late} {
		l.Add("A", position.Position{Lat: 1, Lon: 1, Accuracy: 5, At: at})
		l.Add("A", position.Position{Lat: 2, Lon: 1, Accuracy: 5, Source: position.Google, At: at.Add(time.Second)})
	}
	l.Purge()
	for _, c := range []struct {
		at   time.Time
		want int
	}{{old, 1}, {late, 2}} {
		got, err := l.Points("A", c.at.Add(-time.Minute), c.at.Add(time.Minute))
		if err != nil || len(got) != c.want || got[0].Source != "" {
			t.Errorf("%v : %+v %v", c.at, got, err)
		}
		if d := Distance(got); d != 0 {
			t.Errorf("distance comptée avec une position de Google : %.0f m", d)
		}
	}
}
