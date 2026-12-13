package position

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/proto"
)

func TestPositions(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	path := filepath.Join(t.TempDir(), "positions.json")
	p := Open(path, log)
	for _, bad := range []proto.Position{{Lat: 91}, {Lon: -181}, {Accuracy: -1}, {Age: -1}, {Age: 90000}} {
		if p.Set("A", bad) {
			t.Errorf("acceptée : %+v", bad)
		}
	}
	if !p.Set("A", proto.Position{Lat: 14.7, Lon: -17.4, Accuracy: 5, Age: 30}) {
		t.Fatal("position refusée")
	}
	if age := time.Since(p.Get("A").At); age < 29*time.Second || age > 33*time.Second {
		t.Errorf("âge : %v", age)
	}
	p.Set("A", proto.Position{Lat: 1, Lon: 1, Age: 600}) // plus ancienne : ignorée
	p.Set("B", proto.Position{Lat: 2, Lon: 2})
	p.Save()

	p = Open(path, log)
	if got := p.Get("A"); got == nil || got.Lat != 14.7 {
		t.Fatalf("après redémarrage : %+v", got)
	}
	p.Forget("A")
	if p = Open(path, log); p.Get("A") != nil || p.Get("B") == nil {
		t.Error("seule la position de A doit être effacée")
	}
	os.WriteFile(path, []byte("{"), 0o600)
	if Open(path, log).Get("B") != nil {
		t.Error("un fichier abîmé doit être ignoré")
	}
}
