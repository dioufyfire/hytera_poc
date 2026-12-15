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
