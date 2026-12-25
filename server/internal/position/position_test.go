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

func TestPositionsDeGoogle(t *testing.T) {
	p := Open(filepath.Join(t.TempDir(), "positions.json"), slog.New(slog.NewTextHandler(io.Discard, nil)))
	old := time.Now().AddDate(0, 0, -GoogleDays-1)
	p.SetNearby("A", 14.7, -17.4, 40, Google, old)
	p.SetNearby("B", 14.7, -17.4, 40, Wifi, old)
	p.SetNearby("C", 14.7, -17.4, 40, Google, time.Now())
	p.Confirm("A", time.Now()) // toujours au même endroit : la position n'en est pas moins ancienne
	p.Purge()
	if p.Get("A") != nil || p.Get("B") == nil || p.Get("C") == nil {
		t.Error("seule la position de Google de plus de 29 jours doit être effacée")
	}
}

func TestPositionDeSecours(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	path := filepath.Join(t.TempDir(), "positions.json")
	p := Open(path, log)
	old := time.Now().AddDate(0, 0, -GoogleDays-1)
	p.Set("A", proto.Position{Lat: 1, Age: 3600})
	p.SetNearby("A", 2, 0, 40, Google, time.Now().Add(-30*time.Minute))
	p.SetNearby("A", 3, 0, 40, Google, time.Now().Add(-20*time.Minute))
	p.Save()
	p = Open(path, log)
	if got := p.Get("A"); got.Lat != 3 || got.Backup == nil || got.Backup.Lat != 1 || got.Backup.Backup != nil {
		t.Fatalf("la dernière position GPS doit rester en secours : %+v", got)
	}
	p.Set("A", proto.Position{Lat: 4, Age: 1500}) // GPS arrivé en retard, mais plus récent que le secours
	if got := p.Get("A"); got.Lat != 3 || got.Backup.Lat != 4 {
		t.Errorf("secours non mis à jour : %+v", got)
	}
	p.Set("A", proto.Position{Lat: 5})
	if got := p.Get("A"); got.Lat != 5 || got.Backup != nil {
		t.Errorf("une position GPS récente n'a pas besoin de secours : %+v", got)
	}

	p.SetNearby("B", 6, 0, 10, Wifi, old.Add(-time.Hour))
	p.SetNearby("B", 7, 0, 40, Google, old)
	p.Purge()
	if got := p.Get("B"); got == nil || got.Lat != 6 || got.Source != Wifi {
		t.Errorf("le secours doit remplacer la position de Google effacée : %+v", got)
	}
}
