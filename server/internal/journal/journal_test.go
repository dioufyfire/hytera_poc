package journal

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestJournal(t *testing.T) {
	var out bytes.Buffer
	j := New()
	log := slog.New(j.Handler(slog.NewTextHandler(&out, nil)))
	log.Debug("trop détaillé")
	log.With("radio", "A").Warn("coupée", "raison", "réseau")
	got := j.After(0, 10)
	if len(got) != 1 || got[0].ID != 1 || got[0].Level != "WARN" || got[0].Text != "coupée" {
		t.Fatalf("journal : %+v", got)
	}
	if f := got[0].Fields; len(f) != 2 || f[0] != (Field{"radio", "A"}) || f[1] != (Field{"raison", "réseau"}) {
		t.Errorf("champs : %+v", f)
	}
	if !strings.Contains(out.String(), "raison=réseau") {
		t.Errorf("sortie standard : %s", out.String())
	}
}

func TestJournalPlein(t *testing.T) {
	j := New()
	for range size + 10 {
		j.add(Line{})
	}
	all := j.After(0, 2*size)
	if len(all) != size || all[0].ID != 11 || all[size-1].ID != size+10 {
		t.Errorf("%d lignes, de %d à %d", len(all), all[0].ID, all[len(all)-1].ID)
	}
	if got := j.After(size+8, 10); len(got) != 2 || got[0].ID != size+9 {
		t.Errorf("suite : %+v", got)
	}
	if got := j.After(0, 3); len(got) != 3 || got[2].ID != size+10 {
		t.Errorf("limite : %+v", got)
	}
	if got := j.After(size*10, 5); len(got) != 5 {
		t.Error("un numéro d'avant un redémarrage doit tout relire")
	}
}
