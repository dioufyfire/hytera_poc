package store

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func newStore(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ptt.json")
	if err := Create(path, "Général"); err != nil {
		t.Fatal(err)
	}
	return open(t, path), path
}

func open(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestRadios(t *testing.T) {
	s, path := newStore(t)
	if err := Create(path, "Autre"); err == nil {
		t.Fatal("un fichier existant ne doit pas être écrasé")
	}
	old, err := s.AddDevice(Device{ID: "A1", Label: " Radio 1 ", Groups: []uint16{1, 1}})
	must(t, err)
	if _, err := s.AddDevice(Device{ID: "A1", Label: "Double"}); !errors.Is(err, ErrExists) {
		t.Errorf("doublon : %v", err)
	}
	token, err := s.RenewToken("A1")
	must(t, err)
	for _, d := range []Device{
		{ID: "A2", Label: "x", Groups: []uint16{9}}, // groupe inconnu
		{ID: "A2", Label: "  "},
		{ID: "../A2", Label: "x"},
		{ID: "A2", Label: "x", Priority: 11},
		{ID: "A2", Label: strings.Repeat("é", 41)},
	} {
		var invalid InvalidError
		if _, err := s.AddDevice(d); !errors.As(err, &invalid) {
			t.Errorf("%+v : %v", d, err)
		}
	}

	s.Close()
	s = open(t, path) // relu depuis le disque
	if got, ok := s.Authenticate("A1", token); !ok || got.Device.Label != "Radio 1" || len(got.Groups) != 1 {
		t.Errorf("bon jeton : %+v %v", got, ok)
	}
	for _, c := range [][2]string{{"A1", old}, {"A1", ""}, {"A2", token}} {
		if _, ok := s.Authenticate(c[0], c[1]); ok {
			t.Errorf("accès accordé à tort : %q", c[0])
		}
	}

	must(t, s.SetDevice(Device{ID: "A1", Label: "Radio 1", Disabled: true}))
	if _, ok := s.Authenticate("A1", token); ok {
		t.Error("une radio désactivée doit être refusée")
	}
	must(t, s.SetDevice(Device{ID: "A1", Label: "Radio 1"}))
	if _, ok := s.Authenticate("A1", token); !ok {
		t.Error("une radio réactivée garde son jeton")
	}

	raw, _ := os.ReadFile(path)
	if strings.Contains(string(raw), token) {
		t.Error("le jeton ne doit pas être écrit sur le disque")
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("droits du fichier : %v", info.Mode().Perm())
	}
	must(t, s.RemoveDevice("A1"))
	if err := s.RemoveDevice("A1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("radio absente : %v", err)
	}
}

func TestGroupes(t *testing.T) {
	s, _ := newStore(t)
	g, err := s.AddGroup("Sécurité")
	must(t, err)
	if _, err := s.AddGroup("sécurité"); err == nil {
		t.Error("deux groupes ne peuvent pas avoir le même nom")
	}
	if err := s.RenameGroup(g.ID, "GÉNÉRAL"); err == nil {
		t.Error("renommer vers un nom pris doit échouer")
	}
	must(t, s.RenameGroup(g.ID, "SÉCURITÉ"))
	_, err = s.AddDevice(Device{ID: "A", Label: "A", Groups: []uint16{1, g.ID}})
	must(t, err)
	before, _ := s.Settings("A")
	must(t, s.RemoveGroup(g.ID))
	after, _ := s.Settings("A")
	if !slices.Equal(after.Device.Groups, []uint16{1}) || len(after.Groups) != 1 {
		t.Errorf("après suppression : %+v", after)
	}
	if len(before.Device.Groups) != 2 || before.Equal(after) {
		t.Error("une modification ne doit pas changer les réglages déjà lus")
	}
}

func TestFichierReserve(t *testing.T) {
	s, path := newStore(t)
	if _, err := Open(path); err == nil {
		t.Fatal("un deuxième programme ne doit pas ouvrir le fichier")
	}
	s.Close()
	open(t, path)
}

func TestModificationNonEnregistree(t *testing.T) {
	s, path := newStore(t)
	must(t, os.RemoveAll(filepath.Dir(path)))
	if _, err := s.AddGroup("Perdu"); err == nil {
		t.Fatal("l'écriture devait échouer")
	}
	if len(s.Groups()) != 1 {
		t.Error("une modification non enregistrée ne doit pas s'appliquer")
	}
}

func TestAdministrateurs(t *testing.T) {
	s, path := newStore(t)
	if s.HasAdmin() || s.CheckAdmin("admin", "") {
		t.Error("aucun administrateur au départ")
	}
	if s.SetAdmin("admin", "trop court") == nil {
		t.Error("mot de passe trop court accepté")
	}
	must(t, s.SetAdmin("admin", "premier mot de passe"))
	must(t, s.SetAdmin("admin", "deuxième mot de passe"))
	for password, want := range map[string]bool{
		"premier mot de passe": false, "deuxième mot de passe": true, "": false,
	} {
		if s.CheckAdmin("admin", password) != want {
			t.Errorf("%q : attendu %v", password, want)
		}
	}
	if raw, _ := os.ReadFile(path); strings.Contains(string(raw), "mot de passe") {
		t.Error("le mot de passe ne doit pas être écrit sur le disque")
	}
}

func TestHistoriqueDesAlertes(t *testing.T) {
	s, path := newStore(t)
	first, created, err := s.RaiseAlarm(Alarm{Key: "k", Device: "A", RaisedAt: time.Now()})
	must(t, err)
	if !created || first.ID != 1 {
		t.Fatalf("première alerte : %+v", first)
	}
	// Une alerte en cours de la même radio n'est jamais doublée, même avec une autre clé.
	again, created, err := s.RaiseAlarm(Alarm{Key: "autre", Device: "A"})
	must(t, err)
	if created || again.ID != 1 {
		t.Errorf("doublon : %+v", again)
	}
	s.Close()
	s = open(t, path)
	if a := s.Alarms(); len(a) != 1 || !a[0].Active() {
		t.Fatalf("une alerte en cours doit survivre au redémarrage : %+v", a)
	}
	s.data.Alarms = slices.Grow(s.data.Alarms, maxAlarms)
	for i := range maxAlarms - 1 {
		s.data.Alarms = append(s.data.Alarms, Alarm{ID: uint32(i + 2), Device: "B", AckedAt: time.Now()})
	}
	_, _, err = s.RaiseAlarm(Alarm{Key: "k", Device: "C"})
	must(t, err)
	if a := s.Alarms(); len(a) != maxAlarms || a[0].ID != 1 {
		t.Errorf("%d alertes, la première %+v : l'alerte en cours doit rester", len(a), a[0])
	}
}
