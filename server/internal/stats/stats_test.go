package stats

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/hub"
	"github.com/dioufyfire/hytera_poc/server/internal/proto"
)

func TestCompteurs(t *testing.T) {
	dir, log := t.TempDir(), slog.New(slog.NewTextHandler(io.Discard, nil))
	now := time.Date(2026, 12, 14, 23, 0, 0, 0, time.UTC)
	start := func() *Counter {
		c, err := open(dir, log, func() time.Time { return now })
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	os.WriteFile(filepath.Join(dir, "2024-01-01.json"), []byte("[]"), 0o600)
	c := start()
	if _, err := os.Stat(filepath.Join(dir, "2024-01-01.json")); err == nil {
		t.Error("un jour trop ancien doit être effacé")
	}
	talk := func(id uint64, from string, group uint16, to *hub.Party, frames int) {
		c.TalkStarted(hub.Talk{ID: id, From: hub.Party{Device: from}, Group: group, To: to})
		for range frames {
			c.TalkFrame(id, proto.Frame{})
		}
		c.TalkEnded(id)
	}
	talk(1, "A", 1, nil, 10)
	talk(2, "A", 1, nil, 0) // sans voix : pas compté
	talk(3, "console:XYZ", 0, &hub.Party{Device: "A"}, 5)
	c.CallEnded(hub.Call{From: hub.Party{Device: "console:XYZ"}})
	c.Data("A", 1, 100, 10)
	c.Data("A", 0x8005, 7, 0)
	c.Save()

	c = start() // redémarrage le même jour
	now = now.Add(2 * time.Hour)
	c.Data("A", 1, 1, 1)                        // le lendemain
	for _, saved := range []bool{false, true} { // le jour fini est relu en mémoire, puis sur le disque
		if saved {
			c.Save()
		}
		checkReport(t, c.Report(3, 0))
		if one := c.Report(3, 1); len(one.Rows) != 1 || one.Days[1].Up != 100 {
			t.Errorf("groupe 1 : %+v", one)
		}
	}
}

func checkReport(t *testing.T, got Report) {
	t.Helper()
	if len(got.Days) != 3 || got.Days[0].Up != 0 || got.Days[1].Up != 107 || got.Days[1].Talks != 2 || got.Days[2].Up != 1 {
		t.Errorf("jours : %+v", got.Days)
	}
	want := []Row{
		{"A", 1, Count{Talks: 1, Ms: 600, Up: 101, Down: 11}},
		{"A", Private, Count{Up: 7}},
		{Console, Private, Count{Talks: 1, Ms: 300, Calls: 1}},
	}
	if len(got.Rows) != len(want) {
		t.Fatalf("lignes : %+v", got.Rows)
	}
	for i := range want {
		if got.Rows[i] != want[i] {
			t.Errorf("ligne %d : %+v, attendu %+v", i, got.Rows[i], want[i])
		}
	}
}
