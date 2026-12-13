package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnrolementEtAuthentification(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ptt.json")
	if err := Create(path, "Général"); err != nil {
		t.Fatal(err)
	}
	if err := Create(path, "Autre"); err == nil {
		t.Fatal("un fichier existant ne doit pas être écrasé")
	}
	s, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	old, err := s.Enroll(Device{ID: "A1", Label: "Radio 1", Groups: []uint16{1}})
	if err != nil {
		t.Fatal(err)
	}
	token, err := s.Enroll(Device{ID: "A1", Label: "Radio 1", Groups: []uint16{1}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Enroll(Device{ID: "A2", Groups: []uint16{9}}); err == nil {
		t.Error("un groupe inconnu doit être refusé")
	}

	s, err = Load(path) // relu depuis le disque
	if err != nil {
		t.Fatal(err)
	}
	if d, ok := s.Authenticate("A1", token); !ok || d.Label != "Radio 1" {
		t.Error("le bon jeton doit être accepté")
	}
	for _, c := range [][2]string{{"A1", old}, {"A1", ""}, {"A2", token}} {
		if _, ok := s.Authenticate(c[0], c[1]); ok {
			t.Errorf("accès accordé à tort : %q", c[0])
		}
	}
	s.Devices[0].Disabled = true
	if _, ok := s.Authenticate("A1", token); ok {
		t.Error("une radio désactivée doit être refusée")
	}

	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), token) {
		t.Error("le jeton ne doit pas être écrit sur le disque")
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("droits du fichier : %v", info.Mode().Perm())
	}
}
