package nearby

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/position"
	"github.com/dioufyfire/hytera_poc/server/internal/proto"
	"github.com/dioufyfire/hytera_poc/server/internal/store"
)

type bench struct {
	*Center
	t     *testing.T
	dir   string
	st    *store.Store
	where *position.Tracker
	calls int
	fix   Fix
	err   error
	clock time.Time
}

func newBench(t *testing.T, monthly, reserve int) *bench {
	dir := t.TempDir()
	path := filepath.Join(dir, "ptt.json")
	if err := store.Create(path, "Général"); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.SetNearby(store.Nearby{Enabled: true, Key: "cle", MapKey: "carte", Monthly: monthly, Reserve: reserve}); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	b := &bench{t: t, dir: dir, st: st, where: position.Open(filepath.Join(dir, "positions.json"), log),
		fix: Fix{14.7, -17.4, 40}, clock: time.Now()}
	b.Center = Open(dir, st, b.where, b.answer, log, func() time.Time { return b.clock })
	return b
}

func (b *bench) answer(context.Context, string, proto.Scan) (Fix, error) {
	b.calls++
	return b.fix, b.err
}

func yes() bool { return true }

// scan avance l'horloge, envoie un relevé et attend la réponse du service.
func (b *bench) scan(s proto.Scan) {
	b.t.Helper()
	b.clock = b.clock.Add(6 * time.Minute)
	b.Scan("A", s, yes)
	b.wait()
}

func (b *bench) wait() {
	for range 1000 {
		b.mu.Lock()
		n := len(b.busy)
		b.mu.Unlock()
		if n == 0 {
			return
		}
		time.Sleep(time.Millisecond)
	}
	b.t.Fatal("demande sans fin")
}

func (b *bench) expect(calls int) {
	b.t.Helper()
	if b.calls != calls {
		b.t.Fatalf("%d demandes payantes, attendu %d", b.calls, calls)
	}
}

func wifi(names ...string) proto.Scan {
	var s proto.Scan
	for _, n := range names {
		s.Wifi = append(s.Wifi, proto.Wifi{MAC: "00:11:22:33:44:" + n, DBm: -60})
	}
	return s
}

func cell(id int) proto.Scan {
	return proto.Scan{Cells: []proto.Cell{{Radio: "lte", MCC: 608, MNC: 1, LAC: 10, CID: id, DBm: -90}}}
}

func TestSansBougerRienAPayer(t *testing.T) {
	b := newBench(t, 100, 0)
	b.scan(wifi("01", "02", "03"))
	b.expect(1)
	p := b.where.Get("A")
	if p == nil || p.Source != position.Google || p.Accuracy != 40 {
		t.Fatalf("position : %+v", p)
	}
	at := p.At
	b.scan(wifi("01", "02", "04")) // les mêmes, à un près
	b.expect(1)
	if p = b.where.Get("A"); !p.At.Equal(at) || !p.Seen.After(at) {
		t.Errorf("présence non confirmée : %+v", p)
	}
	b.scan(wifi("11", "12", "13"))
	b.expect(2)
}

func TestWifiApprisParLeGPS(t *testing.T) {
	b := newBench(t, 100, 0)
	s := wifi("01", "02", "03")
	s.Position = &proto.Position{Lat: 14.75, Lon: -17.45, Accuracy: 8}
	b.scan(s)
	if b.where.Get("A") != nil {
		t.Error("la position GPS arrive par son propre message")
	}
	b.scan(wifi("02", "03", "09"))
	b.expect(0)
	if p := b.where.Get("A"); p == nil || p.Source != position.Wifi || position.Meters(p.Lat, p.Lon, 14.75, -17.45) > 1 {
		t.Fatalf("position : %+v", p)
	}
	b.Save()
	again := Open(b.dir, b.st, b.where, b.answer, b.log, b.now)
	if got := again.Status().Places; got != 3 {
		t.Errorf("%d Wi-Fi après redémarrage", got)
	}
	// Un point d'accès qui se déplace sans cesse (véhicule) ne situe plus personne.
	for _, lat := range []float64{14.8, 14.9} {
		s.Position = &proto.Position{Lat: lat, Lon: -17.45, Accuracy: 8}
		b.scan(s)
	}
	b.where.Forget("A")
	b.scan(wifi("01", "02"))
	b.expect(1)
}

func TestPlafondEtReserveSOS(t *testing.T) {
	b := newBench(t, 2, 1)
	for i := range 4 {
		b.scan(wifi(string(rune('1'+i))+"1", string(rune('1'+i))+"2"))
	}
	b.expect(2)
	if _, _, err := b.st.RaiseAlarm(store.Alarm{Device: "A", Label: "A", Key: "k"}); err != nil {
		t.Fatal(err)
	}
	b.scan(wifi("71", "72"))
	b.scan(wifi("81", "82"))
	b.expect(3)
	if u := b.Status().Use["A"]; u != (Use{3, 1}) {
		t.Errorf("compte : %+v", u)
	}
	if u := Open(b.dir, b.st, b.where, b.answer, b.log, b.now).Status().Use["A"]; u.Calls != 3 {
		t.Errorf("compte perdu au redémarrage : %+v", u)
	}
	b.clock = b.clock.AddDate(0, 1, 0)
	b.scan(wifi("91", "92"))
	b.expect(4)
}

func TestErreurs(t *testing.T) {
	b := newBench(t, 100, 0)
	b.err = ErrUnknown
	b.scan(wifi("01", "02"))
	b.scan(wifi("01", "02")) // même endroit : inutile de redemander
	b.expect(1)
	if s := b.Status(); s.Error != "" || len(s.Use) != 0 {
		t.Errorf("état : %+v", s)
	}
	b.err = refused("clé refusée")
	b.scan(wifi("11", "12"))
	b.scan(wifi("21", "22"))
	b.expect(2)
	if b.Status().Error != "clé refusée" {
		t.Errorf("état : %+v", b.Status())
	}
	b.err = nil
	b.Retry()
	b.scan(wifi("21", "22"))
	b.expect(3)
}

func TestAntennesSeules(t *testing.T) {
	b := newBench(t, 100, 0)
	b.fix.Accuracy = 1500
	b.where.SetNearby("A", 14.701, -17.401, 10, "", b.clock) // comme un GPS
	b.scan(cell(1))                                          // position trop récente
	b.expect(0)
	b.clock = b.clock.Add(10 * time.Minute)
	b.scan(cell(1)) // demandée, mais la position du GPS reste possible et meilleure
	b.expect(1)
	if p := b.where.Get("A"); p.Source != "" {
		t.Errorf("position remplacée par une moins bonne : %+v", p)
	}
	b.scan(cell(1))
	b.expect(1)
	b.fix.Lat = 14.9
	b.scan(cell(2))
	b.expect(2)
	if p := b.where.Get("A"); p.Source != position.Google || p.Lat != 14.9 {
		t.Errorf("position : %+v", p)
	}
}

func TestSuiviCoupe(t *testing.T) {
	b := newBench(t, 100, 0)
	b.Scan("A", wifi("01", "02"), func() bool { return false })
	b.expect(0)
	n := 0
	b.Scan("A", wifi("01", "02"), func() bool { n++; return n == 1 }) // hors service avant la réponse
	b.wait()
	b.expect(1)
	if b.where.Get("A") != nil {
		t.Error("position enregistrée hors service")
	}
	b.st.SetNearby(store.Nearby{Monthly: 100})
	b.scan(wifi("11", "12"))
	b.expect(1)
	b.Scan("A", proto.Scan{Age: -1}, yes)
}

func TestTri(t *testing.T) {
	got := clean(proto.Scan{Wifi: []proto.Wifi{
		{MAC: "00:11:22:33:44:01", DBm: -80}, {MAC: "00:11:22:33:44:02", DBm: -50}, {MAC: "00:11:22:33:44:02", DBm: -50},
		{MAC: "02:11:22:33:44:01", DBm: -50}, {MAC: "DA:11:22:33:44:01", DBm: -50}, {MAC: "x", DBm: -50}, {MAC: "00:11:22:33:44:03", DBm: 5},
	}, Cells: []proto.Cell{{Radio: "lte", MCC: 608, MNC: 1, CID: 0x7fffffff}, {Radio: "nr", MCC: 608, CID: 1}, {Radio: "lte", MCC: 608, MNC: 1, LAC: 3, CID: 5}}})
	if len(got.Wifi) != 2 || got.Wifi[0].DBm != -50 || len(got.Cells) != 1 {
		t.Errorf("%+v", got)
	}
	if got = clean(wifi("01")); len(got.Wifi) != 0 {
		t.Error("un Wi-Fi seul ne doit pas partir")
	}
}

func TestGoogle(t *testing.T) {
	code, reply := 200, `{"location":{"lat":14.7,"lng":-17.4},"accuracy":32.5}`
	var sent map[string]any
	key := ""
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent, key = nil, r.URL.Query().Get("key")
		json.NewDecoder(r.Body).Decode(&sent)
		w.WriteHeader(code)
		io.WriteString(w, reply)
	}))
	service := Google(web.URL)
	s := cell(5)
	s.Cells = append(s.Cells, proto.Cell{Radio: "gsm", MCC: 608, MNC: 1, LAC: 1, CID: 2})
	s.Wifi = wifi("01", "02").Wifi
	fix, err := service(t.Context(), "cle", s)
	if err != nil || fix != (Fix{14.7, -17.4, 32.5}) {
		t.Fatal(fix, err)
	}
	if key != "cle" || sent["radioType"] != "lte" || sent["considerIp"] != false || len(sent["cellTowers"].([]any)) != 1 || len(sent["wifiAccessPoints"].([]any)) != 2 {
		t.Errorf("demande : %v", sent)
	}
	for _, c := range []struct {
		code         int
		reason, want string
	}{{404, "notFound", ErrUnknown.Error()}, {400, "keyInvalid", "clé refusée"}, {403, "forbidden", "clé refusée"},
		{403, "dailyLimitExceeded", "quota"}, {403, "userRateLimitExceeded", "trop de demandes"}, {400, "parseError", "erreur de Google"}} {
		code, reply = c.code, `{"error":{"message":"non cle","errors":[{"reason":"`+c.reason+`"}]}}`
		_, err = service(t.Context(), "cle", s)
		if err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "non cle") {
			t.Errorf("%s : %v", c.reason, err)
		}
	}
	web.Close()
	if _, err = service(t.Context(), "tres-secret", s); err == nil || strings.Contains(err.Error(), "tres-secret") {
		t.Error("la clé ne doit pas apparaître dans le journal :", err)
	}
}
