package audit

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func open(t *testing.T, now *time.Time) *Log {
	t.Helper()
	l, err := Open(t.TempDir(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	l.now = func() time.Time { return *now }
	return l
}

func TestListAcrossMonths(t *testing.T) {
	now := time.Date(2026, 11, 30, 23, 0, 0, 0, time.UTC)
	l := open(t, &now)
	l.Add("alice", "connexion", "10.0.0.1", "10.0.0.1")
	now = now.Add(2 * time.Hour) // décembre
	l.Add("bob", "écoute enregistrement", int64(42), "10.0.0.2")
	l.Add("alice", "réglage enregistrement", struct {
		Days int `json:"days"`
	}{90}, "")

	all, more, err := l.List(Filter{From: now.AddDate(0, -1, 0), To: now.Add(time.Hour)})
	if err != nil || more || len(all) != 3 {
		t.Fatalf("got %v %v %v", all, more, err)
	}
	if all[0].Action != "réglage enregistrement" || all[0].Target != `{"days":90}` || all[2].User != "alice" {
		t.Fatalf("ordre ou contenu inattendu : %+v", all)
	}
	if all[1].Target != "42" || all[1].Addr != "10.0.0.2" {
		t.Fatalf("cible : %+v", all[1])
	}

	mine, _, _ := l.List(Filter{From: now.AddDate(0, -1, 0), To: now.Add(time.Hour), User: "alice", Text: "CONNEX"})
	if len(mine) != 1 || mine[0].Action != "connexion" {
		t.Fatalf("filtre : %+v", mine)
	}
	page, more, _ := l.List(Filter{From: now.AddDate(0, -1, 0), To: now.Add(time.Hour), Limit: 2})
	if len(page) != 2 || !more {
		t.Fatalf("page : %v %v", page, more)
	}
	if _, _, err := l.List(Filter{From: now.AddDate(-2, 0, 0), To: now}); err != ErrSpan {
		t.Fatalf("période trop longue acceptée : %v", err)
	}
}

func TestDamagedLineSkipped(t *testing.T) {
	now := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	l := open(t, &now)
	l.Add("alice", "connexion", nil, "")
	f, _ := os.OpenFile(l.path(now), os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(`{"at":"2026-12-01T08:00`) // arrêt pendant l'écriture
	f.Close()
	now = now.Add(time.Minute)
	l.Add("alice", "rapport", "2026-11-01 2026-11-30", "")
	got, _, err := l.List(Filter{From: now.Add(-time.Hour), To: now.Add(time.Hour)})
	if err != nil || len(got) != 2 {
		t.Fatalf("got %v %v", got, err)
	}
	if got[0].Action != "rapport" || got[1].Action != "connexion" {
		t.Fatalf("ligne perdue : %+v", got)
	}
}

func TestPurgeKeepsOneYear(t *testing.T) {
	now := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	l := open(t, &now)
	for _, m := range []string{"2025-11", "2025-12", "2026-01", "2026-12"} {
		os.WriteFile(filepath.Join(l.dir, m+".jsonl"), nil, 0o600)
	}
	os.WriteFile(filepath.Join(l.dir, "notes.txt"), nil, 0o600)
	l.Purge()
	for name, kept := range map[string]bool{"2025-11.jsonl": false, "2025-12.jsonl": true, "2026-01.jsonl": true, "2026-12.jsonl": true, "notes.txt": true} {
		_, err := os.Stat(filepath.Join(l.dir, name))
		if (err == nil) != kept {
			t.Errorf("%s : gardé=%v, attendu %v", name, err == nil, kept)
		}
	}
}

func TestLongTargetCut(t *testing.T) {
	if got := describe(string(make([]byte, 1000))); len(got) > maxTarget+4 {
		t.Fatalf("cible trop longue : %d", len(got))
	}
}
