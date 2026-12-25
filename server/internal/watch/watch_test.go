package watch

import (
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/battery"
	"github.com/dioufyfire/hytera_poc/server/internal/hub"
	"github.com/dioufyfire/hytera_poc/server/internal/position"
	"github.com/dioufyfire/hytera_poc/server/internal/proto"
	"github.com/dioufyfire/hytera_poc/server/internal/store"
)

type peer struct{}

func (peer) Control(proto.Message) {}
func (peer) Voice(proto.Frame)     {}
func (peer) Close(string)          {}

type bench struct {
	*Center
	t     *testing.T
	clock time.Time
	hub   *hub.Hub
	st    *store.Store
}

func newBench(t *testing.T, rules store.Rules) *bench {
	path := filepath.Join(t.TempDir(), "ptt.json")
	if err := store.Create(path, "Général"); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if _, err := st.AddDevice(store.Device{ID: "A", Label: "Awa", Groups: []uint16{1}}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetRules(rules); err != nil {
		t.Fatal(err)
	}
	b := &bench{t: t, clock: time.Date(2026, 12, 15, 10, 0, 0, 0, time.Local), st: st}
	b.hub = hub.New(hub.DefaultLimits, time.Now)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	b.Center = New(st, b.hub, position.Open(filepath.Join(t.TempDir(), "pos.json"), log), battery.New(), log, func() time.Time { return b.clock })
	return b
}

func (b *bench) connect() *hub.Session {
	s := &hub.Session{Device: "A", Label: "Awa"}
	b.hub.Connect(s, peer{}, func() {})
	return s
}

func (b *bench) after(d time.Duration) { b.clock = b.clock.Add(d); b.Check() }

func (b *bench) expect(kinds ...string) {
	b.t.Helper()
	got := []string{}
	for _, a := range b.Active() {
		got = append(got, a.Kind)
	}
	if len(got) != len(kinds) {
		b.t.Fatalf("alertes %v, attendu %v", got, kinds)
	}
	for i := range kinds {
		if got[i] != kinds[i] {
			b.t.Fatalf("alertes %v, attendu %v", got, kinds)
		}
	}
}

func TestBatterieEtHorsLigne(t *testing.T) {
	b := newBench(t, store.Rules{Battery: 15, Offline: 10})
	b.Check()
	b.expect() // jamais vue : pas d'alerte hors ligne
	s := b.connect()
	b.power.Set("A", proto.Battery{Level: 14})
	b.after(time.Second)
	b.expect(Battery)
	b.power.Set("A", proto.Battery{Level: 14, Charging: true})
	b.after(time.Second)
	b.expect()

	b.hub.Disconnect(s)
	b.after(9 * time.Minute)
	b.expect()
	b.after(time.Minute)
	b.expect(Offline)
	if a := b.Active()[0]; a.Value != 10 || a.Label != "Awa" {
		t.Errorf("%+v", a)
	}
	changes, stop := b.Watch()
	defer stop()
	if err := b.See(b.Active()[0].ID, "admin"); err != nil || b.Active()[0].SeenBy != "admin" {
		t.Errorf("vue : %v", err)
	}
	<-changes
	b.connect()
	b.after(time.Second)
	b.expect()
}

func TestArretEtVitesse(t *testing.T) {
	b := newBench(t, store.Rules{Stop: 30, Speed: 90})
	b.connect()
	at := func(lat float64, speed float64) {
		b.where.Set("A", proto.Position{Lat: lat, Lon: -17.4, Speed: speed})
	}
	b.where.Set("A", proto.Position{Lat: 14.7, Lon: -17.4, Age: 60})
	b.after(0)
	b.expect()
	for i := range 30 {
		b.where.Set("A", proto.Position{Lat: 14.7003, Lon: -17.4, Age: 29 - i}) // 33 m : n'a pas bougé
		b.after(time.Minute)
		if i < 29 {
			b.expect()
		}
	}
	b.expect(Stop)
	at(14.702, 95) // 220 m plus loin, à 95 km/h
	b.Check()
	b.expect(Speed)
	if a := b.Active()[0]; a.Value != 95 {
		t.Errorf("%+v", a)
	}
}

func TestHeuresDeService(t *testing.T) {
	b := newBench(t, store.Rules{Battery: 15, Start: "22:00", End: "06:00"})
	b.connect()
	b.power.Set("A", proto.Battery{Level: 5})
	b.after(0) // 10 h : hors service de nuit
	b.expect()
	b.after(13 * time.Hour) // 23 h
	b.expect(Battery)
}

func TestZones(t *testing.T) {
	b := newBench(t, store.Rules{})
	square := func(lat, lon float64) [][2]float64 { // 0,01 degré de côté, environ 1 km
		return [][2]float64{{lat, lon}, {lat + 0.01, lon}, {lat + 0.01, lon + 0.01}, {lat, lon + 0.01}}
	}
	if _, err := b.st.AddZone(store.Zone{Name: "Chantier", Kind: store.Site, Points: square(14.70, -17.45), All: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.st.AddZone(store.Zone{Name: "Dépôt", Kind: store.Forbidden, Points: square(14.705, -17.445), Groups: []uint16{1}}); err != nil {
		t.Fatal(err)
	}
	b.connect()
	at := func(lat, lon, accuracy float64) {
		b.where.Set("A", proto.Position{Lat: lat, Lon: lon, Accuracy: accuracy})
		b.after(time.Second)
	}
	at(14.702, -17.448, 10) // sur le chantier, hors du dépôt
	b.expect()
	at(14.707, -17.443, 10) // dans le dépôt, qui est sur le chantier
	b.expect(ZoneIn)
	if a := b.Active()[0]; a.Zone != "Dépôt" {
		t.Fatalf("alerte : %+v", a)
	}
	at(14.75, -17.40, 500) // position trop vague : rien ne change
	b.expect(ZoneIn)
	at(14.75, -17.40, 10) // loin de tout
	b.expect(ZoneOut)
	b.after(10 * time.Minute) // plus de position récente : l'alerte reste
	b.expect(ZoneOut)
	at(14.702, -17.448, 10)
	b.expect()

	zones := b.st.Zones()
	zones[1].Groups = []uint16{} // le dépôt ne concerne plus personne
	if err := b.st.SetZone(zones[1]); err == nil {
		t.Fatal("zone sans radio acceptée")
	}
	for _, bad := range []store.Zone{
		{Name: "Trop petit", Kind: store.Site, Points: square(1, 1)[:2], All: true},
		{Name: "Chantier", Kind: store.Site, Points: square(1, 1), All: true},
		{Name: "Autre", Kind: "cercle", Points: square(1, 1), All: true},
		{Name: "Groupe", Kind: store.Site, Points: square(1, 1), Groups: []uint16{9}},
	} {
		if _, err := b.st.AddZone(bad); err == nil {
			t.Errorf("zone acceptée : %+v", bad)
		}
	}
}

func TestZonesParWifi(t *testing.T) {
	b := newBench(t, store.Rules{Stop: 5})
	square := func(lat, lon, side float64) [][2]float64 {
		return [][2]float64{{lat, lon}, {lat + side, lon}, {lat + side, lon + side}, {lat, lon + side}}
	}
	for _, z := range []store.Zone{
		{Name: "Dépôt", Kind: store.Forbidden, Points: square(14.70, -17.45, 0.01), All: true}, // environ 1 km de côté
		{Name: "Guérite", Kind: store.Site, Points: square(14.70, -17.45, 0.0005), All: true},  // environ 55 m
	} {
		if _, err := b.st.AddZone(z); err != nil {
			t.Fatal(err)
		}
	}
	b.connect()
	see := func(source string, lat, lon, accuracy float64) {
		b.clock = b.clock.Add(6 * time.Minute)
		b.where.SetNearby("A", lat, lon, accuracy, source, b.clock)
		b.Check()
	}
	wifi := func(lat, lon, accuracy float64) { see(position.Wifi, lat, lon, accuracy) }
	const depotLat, depotLon = 14.705, -17.445
	const siteLat, siteLon = 14.70025, -17.44975 // au milieu de la guérite, au bord du dépôt

	for range 3 {
		see(position.Google, depotLat, depotLon, 20) // jamais avec Google
	}
	b.expect()
	wifi(depotLat, depotLon, 60)
	b.expect() // un seul relevé
	b.after(time.Minute)
	b.expect() // le même, revu
	b.clock = b.clock.Add(5 * time.Minute)
	b.where.Confirm("A", b.clock) // deuxième relevé, au même endroit
	b.Check()
	b.expect(ZoneOut, ZoneIn) // la plus récente d'abord
	b.after(10 * time.Minute) // plus rien de récent : les alertes restent
	b.expect(ZoneOut, ZoneIn) // la plus récente d'abord

	wifi(siteLat, siteLon, 60)
	b.expect(ZoneOut, ZoneIn)  // la plus récente d'abord
	wifi(siteLat, siteLon, 60) // revenue sur le site ; toujours peut-être dans le dépôt
	b.expect(ZoneIn)
	wifi(14.75, -17.40, 60)
	see(position.Google, 14.75, -17.40, 20) // coupe la suite de relevés
	wifi(14.75, -17.40, 60)
	b.expect(ZoneIn)
	wifi(14.75, -17.40, 150) // trop vague, de même
	wifi(14.75, -17.40, 60)
	b.expect(ZoneIn)
	b.clock = b.clock.Add(time.Hour)
	wifi(14.75, -17.40, 60) // trop longtemps après
	b.expect(ZoneIn)
	wifi(14.75, -17.40, 60)
	b.expect(ZoneOut)
}
