package store

import (
	"errors"
	"testing"
	"time"
)

func TestAffectations(t *testing.T) {
	s, path := newStore(t)
	for _, id := range []string{"A", "B"} {
		_, err := s.AddDevice(Device{ID: id, Label: "Radio " + id, Groups: []uint16{1}})
		must(t, err)
	}
	awa, err := s.AddEmployee(Employee{Name: " Awa ", Number: "E1"})
	must(t, err)
	var invalid InvalidError
	for _, e := range []Employee{{Name: " "}, {Name: "Autre", Number: "e1"}} {
		if _, err := s.AddEmployee(e); !errors.As(err, &invalid) {
			t.Errorf("%+v : %v", e, err)
		}
	}
	start := time.Now()
	must(t, s.Assign("A", awa.ID, nil))
	onA := time.Now()
	must(t, s.Assign("B", awa.ID, nil)) // sa radio A est libérée
	if d := s.Devices(); d[0].Employee != 0 || d[1].Employee != awa.ID {
		t.Errorf("une seule radio par employé : %+v", d)
	}
	must(t, s.SetDevice(Device{ID: "B", Label: "Nouveau nom", Groups: []uint16{1}}))
	if d := s.Devices()[1]; d.Employee != awa.ID {
		t.Error("changer les réglages garde l'affectation")
	}

	poi, err := s.AddPOI(POI{Name: "Entrepôt"})
	must(t, err)
	must(t, s.Assign("A", 0, &Place{Name: "Poste Est", Client: "Alpha", POI: poi.ID}))
	must(t, s.RemovePOI(poi.ID))
	if p := s.Devices()[0].Place; p == nil || p.POI != 0 || p.Name != "Poste Est" {
		t.Errorf("point supprimé : %+v", p)
	}
	for _, err := range []error{s.Assign("A", 9, nil), s.Assign("A", 0, &Place{}), s.Assign("A", awa.ID, &Place{Name: "x"}), s.Assign("A", 0, &Place{Name: "x", POI: 7})} {
		if !errors.As(err, &invalid) {
			t.Errorf("affectation acceptée à tort : %v", err)
		}
	}
	if err := s.Assign("Z", 0, nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("radio inconnue : %v", err)
	}

	must(t, s.SetEmployee(Employee{ID: awa.ID, Name: "Awa Ndiaye"}))
	must(t, s.RemoveEmployee(awa.ID))
	s.Close()
	s = open(t, path)
	if s.Devices()[1].Employee != 0 || len(s.Employees()) != 0 {
		t.Error("la suppression libère la radio")
	}
	for _, c := range []struct {
		device string
		at     time.Time
		want   string
	}{{"A", start.Add(-time.Second), ""}, {"A", onA, "Awa Ndiaye"}, {"A", time.Now(), "Poste Est"}, {"B", time.Now(), ""}} {
		if got := s.HolderAt(c.device, c.at); got != c.want {
			t.Errorf("%s à %v : %q, attendu %q", c.device, c.at, got, c.want)
		}
	}
}

func TestAnciensPorteursOublies(t *testing.T) {
	now := time.Now()
	d := data{}
	d.note("A", 0, "un", now.Add(-3*keepHolders))
	d.note("B", 0, "stable", now.Add(-3*keepHolders))
	d.note("A", 0, "deux", now.Add(-2*keepHolders))
	d.note("A", 0, "trois", now)
	if len(d.Holders) != 3 || d.Holders[0].Name != "stable" || d.Holders[1].Name != "deux" || d.Holders[2].Name != "trois" {
		t.Errorf("gardés : %+v", d.Holders)
	}
}
