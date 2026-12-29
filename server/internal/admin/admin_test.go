package admin

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/alarm"
	"github.com/dioufyfire/hytera_poc/server/internal/audit"
	"github.com/dioufyfire/hytera_poc/server/internal/battery"
	"github.com/dioufyfire/hytera_poc/server/internal/history"
	"github.com/dioufyfire/hytera_poc/server/internal/hub"
	"github.com/dioufyfire/hytera_poc/server/internal/journal"
	"github.com/dioufyfire/hytera_poc/server/internal/message"
	"github.com/dioufyfire/hytera_poc/server/internal/position"
	"github.com/dioufyfire/hytera_poc/server/internal/proto"
	"github.com/dioufyfire/hytera_poc/server/internal/stats"
	"github.com/dioufyfire/hytera_poc/server/internal/store"
	"github.com/dioufyfire/hytera_poc/server/internal/trail"
	"github.com/dioufyfire/hytera_poc/server/internal/update"
	"github.com/dioufyfire/hytera_poc/server/internal/watch"
)

const password = "un mot de passe de test"

type bench struct {
	t      *testing.T
	store  *store.Store
	hub    *hub.Hub
	alarms *alarm.Center
	where  *position.Tracker
	power  *battery.Tracker
	past   *history.Recorder
	api    http.Handler
	cookie *http.Cookie
}

func newBench(t *testing.T) *bench {
	path := filepath.Join(t.TempDir(), "ptt.json")
	if err := store.Create(path, "Général"); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.SetAdmin("admin", password); err != nil {
		t.Fatal(err)
	}
	h := hub.New(hub.DefaultLimits, time.Now)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	alarms := alarm.New(st, h, log)
	positions := position.Open(filepath.Join(t.TempDir(), "positions.json"), log)
	tracks, err := trail.Open(filepath.Join(t.TempDir(), "tracks"), func() int { return st.Recording().Days }, log)
	if err != nil {
		t.Fatal(err)
	}
	positions.Record(tracks)
	messages := message.Open(filepath.Join(t.TempDir(), "messages.json"), st, h, log)
	past, err := history.Open(filepath.Join(t.TempDir(), "history"), filepath.Join(t.TempDir(), "history.key"), st, log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(past.Close)
	h.Record(past)
	batteries := battery.New()
	counts, err := stats.Open(filepath.Join(t.TempDir(), "stats"), log)
	if err != nil {
		t.Fatal(err)
	}
	alerts := watch.New(st, h, positions, batteries, log, time.Now)
	alerts.Record(filepath.Join(t.TempDir(), "alerts.jsonl"))
	updates, err := update.Open(filepath.Join(t.TempDir(), "app"), h.Send, log)
	if err != nil {
		t.Fatal(err)
	}
	access, err := audit.Open(filepath.Join(t.TempDir(), "audit"), log)
	if err != nil {
		t.Fatal(err)
	}
	return &bench{t: t, past: past, store: st, hub: h, alarms: alarms, where: positions, power: batteries, api: New(st, h, alarms, positions, batteries, messages, past, journal.New(), access, counts, updates, alerts, tracks, func(w http.ResponseWriter, _ *http.Request, _ string, group uint16, _ string, _ bool, valid func() bool) {
		fmt.Fprint(w, group, valid())
	}, false, log).Handler()}
}

// call envoie une demande, vérifie le code de réponse et décode la réponse dans out.
func (b *bench) call(method, path, body string, status int, out any) *httptest.ResponseRecorder {
	b.t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if b.cookie != nil {
		r.AddCookie(b.cookie)
	}
	w := httptest.NewRecorder()
	b.api.ServeHTTP(w, r)
	if w.Code != status {
		b.t.Fatalf("%s %s : %d %s, attendu %d", method, path, w.Code, w.Body, status)
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			b.t.Fatal(err)
		}
	}
	return w
}

func (b *bench) login(password string, status int) {
	b.t.Helper()
	w := b.call("POST", "/api/login", `{"user":"admin","password":"`+password+`"}`, status, nil)
	if status == 204 {
		b.cookie = w.Result().Cookies()[0]
	}
}

type peer struct{ closed string }

func (p *peer) Control(proto.Message) {}
func (p *peer) Voice(proto.Frame)     {}
func (p *peer) Close(code string)     { p.closed = code }

func (b *bench) connect(id string) *peer {
	p := &peer{}
	s := &hub.Session{Device: id, Label: id, Allowed: []uint16{1}}
	b.hub.Connect(s, p, func() {})
	b.hub.Join(s, 1)
	return p
}

func TestToutExigeUneConnexion(t *testing.T) {
	b := newBench(t)
	for _, c := range []string{
		"GET /api/state", "POST /api/password", "POST /api/devices", "PUT /api/devices/A", "DELETE /api/devices/A",
		"POST /api/devices/A/token", "POST /api/groups", "PUT /api/groups/1", "DELETE /api/groups/1",
		"GET /api/voice", "PUT /api/console", "GET /api/messages", "POST /api/messages", "GET /api/history", "GET /api/history/1/audio", "PUT /api/recording", "GET /api/events", "GET /api/alarms", "POST /api/alarms/1/ack", "POST /api/alerts/1/seen", "GET /api/devices/A/track", "GET /api/report",
		"PUT /api/rules", "GET /api/nearby", "PUT /api/nearby", "POST /api/zones", "PUT /api/zones/1", "DELETE /api/zones/1", "POST /api/pois", "PUT /api/pois/1", "DELETE /api/pois/1", "GET /api/app", "PUT /api/app", "DELETE /api/app", "PUT /api/brand", "PUT /api/brand/logo", "DELETE /api/brand/logo", "GET /api/logs", "GET /api/audit", "GET /api/stats", "GET /api/users", "POST /api/users", "PUT /api/users/a", "DELETE /api/users/a", "POST /api/users/a/password",
	} {
		method, path, _ := strings.Cut(c, " ")
		b.call(method, path, "{}", 401, nil)
	}
	b.cookie = &http.Cookie{Name: cookieName, Value: "invente"}
	b.call("GET", "/api/state", "", 401, nil)
}

func TestConnexion(t *testing.T) {
	b := newBench(t)
	b.login("faux", 403)
	b.login(password, 204)
	if c := b.cookie; !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode {
		t.Errorf("cookie mal protégé : %+v", c)
	}
	b.call("GET", "/api/state", "", 200, nil)

	old := b.cookie
	b.call("POST", "/api/password", `{"current":"faux","new":"un autre mot de passe"}`, 403, nil)
	b.call("POST", "/api/password", `{"current":"`+password+`","new":"court"}`, 400, nil)
	w := b.call("POST", "/api/password", `{"current":"`+password+`","new":"un autre mot de passe"}`, 204, nil)
	b.call("GET", "/api/state", "", 401, nil) // l'ancienne connexion est fermée
	b.cookie = w.Result().Cookies()[0]
	b.call("GET", "/api/state", "", 200, nil)
	b.call("POST", "/api/logout", "", 204, nil)
	b.call("GET", "/api/state", "", 401, nil)
	b.cookie = old
	b.login(password, 403)
}

func TestComptes(t *testing.T) {
	b := newBench(t)
	b.login(password, 204)
	admin := b.cookie
	var added passwordReply
	b.call("POST", "/api/users", `{"user":"Awa","operator":true}`, 201, &added)
	b.call("POST", "/api/users", `{"user":"awa"}`, 400, nil)
	b.call("DELETE", "/api/users/admin", "", 400, nil) // son propre compte
	b.call("PUT", "/api/users/admin", `{"operator":true}`, 400, nil)
	b.call("PUT", "/api/users/inconnu", `{}`, 404, nil)
	b.call("POST", "/api/devices", `{"id":"A","label":"Radio A"}`, 201, nil)

	login := func(password string, status int) {
		b.cookie = nil
		w := b.call("POST", "/api/login", `{"user":"Awa","password":"`+password+`"}`, status, nil)
		if status == 204 {
			b.cookie = w.Result().Cookies()[0]
		}
	}
	login(added.Password, 204)
	operator := b.cookie
	var got state
	b.call("GET", "/api/state", "", 200, &got)
	if got.User != "Awa" || !got.Operator {
		t.Errorf("état : %+v", got)
	}
	// L'opérateur exploite, sans rien régler.
	for _, c := range []string{"GET /api/messages", "GET /api/history", "GET /api/alarms", "GET /api/voice?group=1", "GET /api/devices/A/track?from=2026-12-15T00:00:00Z&to=2026-12-15T10:00:00Z"} {
		method, path, _ := strings.Cut(c, " ")
		b.call(method, path, "", 200, nil)
	}
	for _, c := range []string{
		"POST /api/devices", "PUT /api/devices/A", "DELETE /api/devices/A", "POST /api/devices/A/token",
		"POST /api/groups", "PUT /api/groups/1", "DELETE /api/groups/1", "PUT /api/console", "PUT /api/recording",
		"PUT /api/rules", "GET /api/nearby", "PUT /api/nearby", "POST /api/zones", "PUT /api/zones/1", "DELETE /api/zones/1", "POST /api/pois", "PUT /api/pois/1", "DELETE /api/pois/1", "GET /api/app", "PUT /api/app", "DELETE /api/app", "PUT /api/brand", "PUT /api/brand/logo", "DELETE /api/brand/logo", "GET /api/logs", "GET /api/audit", "GET /api/stats", "GET /api/users", "POST /api/users", "PUT /api/users/Awa", "DELETE /api/users/admin", "POST /api/users/admin/password", "DELETE /api/users/admin/second-factor",
	} {
		method, path, _ := strings.Cut(c, " ")
		b.call(method, path, "{}", 403, nil)
	}
	// Changer son mot de passe ne donne pas d'autres droits.
	w := b.call("POST", "/api/password", `{"current":"`+added.Password+`","new":"mot de passe de Awa"}`, 204, nil)
	b.cookie = w.Result().Cookies()[0]
	b.call("GET", "/api/users", "", 403, nil)
	operator, b.cookie = b.cookie, admin

	// Les nouveaux droits valent tout de suite, sans se reconnecter.
	b.call("PUT", "/api/users/Awa", `{"operator":false}`, 204, nil)
	b.cookie = operator
	b.call("GET", "/api/users", "", 200, nil)
	b.call("PUT", "/api/users/admin", `{"operator":true}`, 204, nil)
	b.call("DELETE", "/api/users/admin", "", 204, nil)
	b.cookie = admin
	b.call("GET", "/api/state", "", 401, nil)

	if _, err := b.store.AddUser(store.User{User: "Moussa", Operator: true}); err != nil {
		t.Fatal(err)
	}
	b.cookie = operator
	var reset passwordReply
	b.call("POST", "/api/users/Moussa/password", "", 200, &reset)
	if !b.store.CheckAdmin("Moussa", reset.Password) {
		t.Error("le nouveau mot de passe doit marcher")
	}
	if err := b.store.SetOperator("Awa", true); err == nil {
		t.Error("le dernier administrateur doit le rester")
	}
	if err := b.store.RemoveUser("Awa"); err == nil {
		t.Error("le dernier administrateur ne peut pas être supprimé")
	}
}

func TestPersonnalisation(t *testing.T) {
	b := newBench(t)
	var got brandReply
	b.call("GET", "/api/brand", "", 200, &got) // sans connexion
	if got.Color != "#0b6478" || got.Logo != "" {
		t.Errorf("par défaut : %+v", got)
	}
	b.call("GET", "/api/brand/logo", "", 404, nil)
	b.login(password, 204)
	b.call("PUT", "/api/brand", `{"name":"Sécurité Plus","color":"#c0392b"}`, 204, nil)
	b.call("PUT", "/api/brand", `{"name":"x","color":"rouge"}`, 400, nil)
	b.call("PUT", "/api/brand/logo", "<svg onload=alert(1)></svg>", 400, nil)
	png := "\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 40)
	b.call("PUT", "/api/brand/logo", png, 200, &got)
	if got.Name != "Sécurité Plus" || got.Logo == "" {
		t.Errorf("après réglage : %+v", got)
	}
	b.cookie = nil
	w := b.call("GET", "/api/brand/logo?v="+got.Logo, "", 200, nil)
	if w.Header().Get("Content-Type") != "image/png" || w.Body.String() != png {
		t.Errorf("logo : %q %q", w.Header().Get("Content-Type"), w.Body.String())
	}
	b.login(password, 204)
	b.call("DELETE", "/api/brand/logo", "", 204, nil)
	b.call("GET", "/api/brand/logo", "", 404, nil)
}

func TestStatistiques(t *testing.T) {
	b := newBench(t)
	b.login(password, 204)
	b.call("GET", "/api/stats", "", 400, nil)
	b.call("GET", "/api/stats?days=999", "", 400, nil)
	var got stats.Report
	b.call("GET", "/api/stats?days=7", "", 200, &got)
	if len(got.Days) != 7 || got.Rows == nil {
		t.Errorf("rapport : %+v", got)
	}
}

func TestTropDEssais(t *testing.T) {
	b := newBench(t)
	for range maxFailures {
		b.login("faux", 403)
	}
	b.login(password, 429)
}

func TestAutreSiteRefuse(t *testing.T) {
	b := newBench(t)
	b.login(password, 204)
	r := httptest.NewRequest("POST", "/api/groups", strings.NewReader(`{"name":"Pirate"}`))
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	r.AddCookie(b.cookie)
	w := httptest.NewRecorder()
	b.api.ServeHTTP(w, r)
	if w.Code != 403 || len(b.store.Groups()) != 1 {
		t.Errorf("demande d'un autre site : %d", w.Code)
	}
}

func TestRadiosEnDirect(t *testing.T) {
	b := newBench(t)
	b.login(password, 204)
	var added tokenReply
	b.call("POST", "/api/devices", `{"id":"A","label":"Accueil","groups":[1]}`, 201, &added)
	b.call("POST", "/api/devices", `{"id":"A","label":"Accueil","groups":[1]}`, 409, nil)
	b.call("POST", "/api/devices", `{"id":"B","label":"","groups":[1]}`, 400, nil)
	b.call("POST", "/api/devices", `pas du json`, 400, nil)
	if _, ok := b.store.Authenticate("A", added.Token); !ok {
		t.Error("le jeton donné doit marcher")
	}

	p := b.connect("A")
	var got state
	b.call("GET", "/api/state", "", 200, &got)
	if d := got.Devices[0]; !d.Online || d.Group != 1 || d.Label != "Accueil" {
		t.Errorf("état : %+v", d)
	}
	if body := b.call("GET", "/api/state", "", 200, nil).Body.String(); strings.Contains(body, "token") || strings.Contains(body, "pbkdf2") {
		t.Error("l'état ne doit contenir aucun secret")
	}

	// Enregistrer sans rien changer ne coupe pas la radio.
	b.call("PUT", "/api/devices/A", `{"label":"Accueil","groups":[1]}`, 204, nil)
	if p.closed != "" {
		t.Errorf("coupée sans raison : %s", p.closed)
	}
	for _, c := range []struct{ method, path, body, code string }{
		{"PUT", "/api/devices/A", `{"label":"Entrée","groups":[1]}`, proto.ErrUpdated},
		{"PUT", "/api/groups/1", `{"name":"Tous"}`, proto.ErrUpdated},
		{"PUT", "/api/devices/A", `{"label":"Entrée","groups":[1],"disabled":true}`, proto.ErrAuth},
		{"DELETE", "/api/groups/1", ``, proto.ErrUpdated},
		{"DELETE", "/api/devices/A", ``, proto.ErrAuth},
	} {
		p := b.connect("A")
		b.call(c.method, c.path, c.body, 204, nil)
		if p.closed != c.code {
			t.Errorf("%s %s : fermée avec %q, attendu %q", c.method, c.path, p.closed, c.code)
		}
	}
	b.call("PUT", "/api/devices/A", `{"label":"Entrée"}`, 404, nil)
	b.call("DELETE", "/api/groups/99999", "", 404, nil)
}

func TestNouveauJeton(t *testing.T) {
	b := newBench(t)
	b.login(password, 204)
	var first, second tokenReply
	b.call("POST", "/api/devices", `{"id":"A","label":"A","groups":[]}`, 201, &first)
	p := b.connect("A")
	b.call("POST", "/api/devices/A/token", "", 200, &second)
	if _, ok := b.store.Authenticate("A", first.Token); ok || p.closed != proto.ErrAuth {
		t.Error("l'ancien jeton doit être refusé et la radio coupée")
	}
	if _, ok := b.store.Authenticate("A", second.Token); !ok {
		t.Error("le nouveau jeton doit marcher")
	}
}

func TestAdresseDerriereProxy(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("X-Forwarded-For", "1.1.1.1, 2.2.2.2")
	if got := (&API{proxy: true}).client(r); got != "2.2.2.2" {
		t.Errorf("derrière un proxy : %s", got)
	}
	if got := (&API{}).client(r); got != "192.0.2.1" {
		t.Errorf("en direct : %s", got)
	}
}

func TestSOS(t *testing.T) {
	b := newBench(t)
	b.login(password, 204)
	if _, err := b.store.AddDevice(store.Device{ID: "A", Label: "Accueil", Groups: []uint16{1}}); err != nil {
		t.Fatal(err)
	}
	changes, stop := b.alarms.Watch()
	defer stop()
	s := &hub.Session{Device: "A", Label: "Accueil", Allowed: []uint16{1}}
	b.hub.Connect(s, &peer{}, func() {})
	b.alarms.Raise(s, "cle", "")
	<-changes

	var got state
	b.call("GET", "/api/state", "", 200, &got)
	if len(got.Alarms) != 1 || got.Alarms[0].AckedAt != nil || got.Alarms[0].Label != "Accueil" || got.Alarms[0].Group != 1 {
		t.Fatalf("alerte en cours : %+v", got.Alarms)
	}
	b.call("POST", "/api/alarms/9/ack", "", 404, nil)
	b.call("POST", "/api/alarms/1/ack", "", 204, nil)
	<-changes
	b.call("POST", "/api/alarms/1/ack", "", 204, nil) // déjà prise en charge : sans effet
	b.call("GET", "/api/state", "", 200, &got)
	if len(got.Alarms) != 0 {
		t.Fatalf("alerte traitée encore en cours : %+v", got.Alarms)
	}
	var all []alarmState
	b.call("GET", "/api/alarms", "", 200, &all)
	if len(all) != 1 || all[0].AckedAt == nil || all[0].AckedBy != "admin" {
		t.Fatalf("historique des alertes : %+v", all)
	}
}

func TestEvenementsEnDirect(t *testing.T) {
	b := newBench(t)
	b.login(password, 204)
	web := httptest.NewServer(b.api)
	defer web.Close()
	r, _ := http.NewRequest("GET", web.URL+"/api/events", nil)
	r.AddCookie(b.cookie)
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	lines := bufio.NewReader(resp.Body)
	expect := func(want string) {
		t.Helper()
		for {
			line, err := lines.ReadString('\n')
			if err != nil {
				t.Fatal(err)
			}
			if strings.TrimSpace(line) != "" {
				if strings.TrimSpace(line) != want {
					t.Fatalf("reçu %q, attendu %q", line, want)
				}
				return
			}
		}
	}
	expect("data: ok")
	s := &hub.Session{Device: "A", Label: "A"}
	b.hub.Connect(s, &peer{}, func() {})
	b.alarms.Raise(s, "cle", "")
	expect("data: alarm")
}

func TestPositionDansLaConsole(t *testing.T) {
	b := newBench(t)
	b.login(password, 204)
	if _, err := b.store.AddDevice(store.Device{ID: "A", Label: "A"}); err != nil {
		t.Fatal(err)
	}
	b.where.Set("A", proto.Position{Lat: 14.7, Lon: -17.4})
	var got state
	b.call("GET", "/api/state", "", 200, &got)
	if p := got.Devices[0].Position; p == nil || p.Lon != -17.4 {
		t.Fatalf("position : %+v", p)
	}
	b.call("PUT", "/api/devices/A", `{"label":"A","no_location":true}`, 204, nil)
	got = state{}
	b.call("GET", "/api/state", "", 200, &got)
	if got.Devices[0].Position != nil || !got.Devices[0].NoLocation || b.where.Get("A") != nil {
		t.Error("couper le suivi doit effacer la position")
	}
}

func TestLocalisationSansGPSReglages(t *testing.T) {
	b := newBench(t)
	b.login(password, 204)
	b.call("PUT", "/api/nearby", `{"enabled":true,"key":"secret-42","monthly":100,"reserve":10}`, 400, nil) // sans clé de carte
	b.call("PUT", "/api/nearby", `{"enabled":true,"key":"secret-42","map_key":"carte-7","monthly":-1}`, 400, nil)
	b.call("PUT", "/api/nearby", `{"enabled":true,"key":"secret-42","map_key":"carte-7","monthly":100,"reserve":10}`, 204, nil)
	b.call("PUT", "/api/nearby", `{"enabled":true,"key":"","monthly":150,"reserve":10}`, 204, nil) // garde la clé
	if n := b.store.Nearby(); n.Key != "secret-42" || n.Monthly != 150 {
		t.Errorf("réglages : %+v", n)
	}
	var got nearbyReply
	w := b.call("GET", "/api/nearby", "", 200, &got)
	if !got.Enabled || !got.HasKey || !got.HasMap || got.Monthly != 150 || got.Status.Use == nil {
		t.Errorf("réponse : %+v", got)
	}
	for _, body := range []string{w.Body.String(), b.call("GET", "/api/state", "", 200, nil).Body.String(), b.call("GET", "/api/audit?from="+time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)+"&to="+time.Now().Add(time.Hour).UTC().Format(time.RFC3339), "", 200, nil).Body.String()} {
		if strings.Contains(body, "secret-42") {
			t.Error("la clé ne doit jamais sortir du serveur")
		}
	}
	var st state
	b.call("GET", "/api/state", "", 200, &st)
	if st.GoogleMap != "carte-7" {
		t.Errorf("clé de la carte : %q", st.GoogleMap)
	}
	b.call("PUT", "/api/nearby", `{"monthly":150}`, 204, nil)
	st = state{}
	b.call("GET", "/api/state", "", 200, &st)
	if st.GoogleMap != "" {
		t.Error("carte Google alors que l'option est désactivée")
	}
}

func TestBatterieDansLaConsole(t *testing.T) {
	b := newBench(t)
	b.login(password, 204)
	b.call("POST", "/api/devices", `{"id":"A","label":"A"}`, 201, nil)
	var got state
	b.call("GET", "/api/state", "", 200, &got)
	if got.Devices[0].Battery != nil {
		t.Error("niveau inconnu attendu")
	}
	b.power.Set("A", proto.Battery{Level: 12})
	b.call("GET", "/api/state", "", 200, &got)
	if p := got.Devices[0].Battery; p == nil || p.Level != 12 {
		t.Errorf("batterie : %+v", p)
	}
	b.call("DELETE", "/api/devices/A", "", 204, nil)
	if b.power.Get("A") != nil {
		t.Error("niveau gardé après la suppression")
	}
}

func TestVoixDeLaConsole(t *testing.T) {
	b := newBench(t)
	b.login(password, 204)
	b.call("GET", "/api/voice?group=9", "", 404, nil)
	b.call("GET", "/api/voice?group=1", "", 200, nil)
	b.call("GET", "/api/voice?call=inconnue", "", 404, nil)
	var got state
	b.call("GET", "/api/state", "", 200, &got)
	if got.Console.Label != "Console" || got.Console.Priority != store.MaxPriority {
		t.Errorf("réglage par défaut : %+v", got.Console)
	}
	b.call("PUT", "/api/console", `{"label":"","priority":1}`, 400, nil)
	b.call("PUT", "/api/console", `{"label":"PC sécurité","priority":4}`, 204, nil)
	b.call("GET", "/api/state", "", 200, &got)
	if got.Console.Label != "PC sécurité" || got.Console.Priority != 4 {
		t.Errorf("réglage : %+v", got.Console)
	}
}

func TestMessages(t *testing.T) {
	b := newBench(t)
	b.login(password, 204)
	b.call("POST", "/api/devices", `{"id":"A","label":"Accueil","groups":[1]}`, 201, nil)
	p := b.connect("A")
	b.call("POST", "/api/messages", `{"group":1,"text":""}`, 400, nil)
	b.call("POST", "/api/messages", `{"to":"Z","text":"a"}`, 404, nil)
	b.call("POST", "/api/messages", `{"group":1,"text":"Bonjour"}`, 204, nil)
	var list []struct {
		By, Text string
		Status   map[string]int
	}
	b.call("GET", "/api/messages", "", 200, &list)
	if len(list) != 1 || list[0].By != "admin" || list[0].Text != "Bonjour" || len(list[0].Status) != 1 {
		t.Errorf("messages : %+v", list)
	}
	var got state
	b.call("GET", "/api/state", "", 200, &got)
	if got.Messages == 0 || len(got.Console.Texts) == 0 {
		t.Errorf("état : %+v", got)
	}

	// Les réponses rapides sont reçues à la connexion : les radios se reconnectent.
	b.call("PUT", "/api/console", `{"label":"Console","priority":10,"texts":["Oui",""]}`, 400, nil)
	b.call("PUT", "/api/console", `{"label":"PC","priority":10,"texts":["Bien reçu","Oui","Non","J'arrive","Rappelez-moi"]}`, 204, nil)
	if p.closed != "" {
		t.Error("mêmes réponses : rien à recevoir")
	}
	b.call("PUT", "/api/console", `{"label":"PC","priority":10,"texts":[]}`, 204, nil)
	if p.closed != proto.ErrUpdated {
		t.Errorf("fermeture : %q", p.closed)
	}
	b.call("GET", "/api/state", "", 200, &got)
	if got.Console.Texts == nil || len(got.Console.Texts) != 0 {
		t.Errorf("réponses : %v", got.Console.Texts)
	}
}

func TestHistorique(t *testing.T) {
	b := newBench(t)
	b.login(password, 204)
	s := &hub.Session{Device: "A", Label: "Accueil", Allowed: []uint16{1}}
	b.hub.Connect(s, &peer{}, func() {})
	b.hub.Join(s, 1)
	b.hub.Request(s)
	b.hub.Voice(s, proto.Frame{Kind: proto.KindVoice, Group: 1, Opus: []byte{0x58, 1, 2}})
	b.hub.Release(s)
	for deadline := time.Now().Add(3 * time.Second); b.past.Revision() == 0; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("rien d'enregistré")
		}
	}
	var list []history.Entry
	b.call("GET", "/api/history?group=1&device=A", "", 200, &list)
	if len(list) != 1 || !list[0].Audio || list[0].From.Label != "Accueil" {
		t.Fatalf("historique : %+v", list)
	}
	w := b.call("GET", fmt.Sprintf("/api/history/%d/audio", list[0].ID), "", 200, nil)
	if w.Header().Get("Content-Type") != "audio/ogg" || !strings.HasPrefix(w.Body.String(), "OggS") {
		t.Errorf("son : %v", w.Header())
	}
	b.call("GET", "/api/history?group=2", "", 200, &list)
	if len(list) != 0 {
		t.Errorf("autre groupe : %+v", list)
	}
	b.call("GET", "/api/history?before=demain", "", 400, nil)
	b.call("GET", "/api/history/1/audio", "", 404, nil)
	b.call("PUT", "/api/recording", `{"days":0}`, 400, nil)
	b.call("PUT", "/api/recording", `{"days":30,"groups":false,"private":true}`, 204, nil)
	var got state
	b.call("GET", "/api/state", "", 200, &got)
	if got.Recording != (store.Recording{Days: 30, Private: true}) || got.History == 0 {
		t.Errorf("état : %+v", got)
	}
}

func TestAlertesAutomatiquesEtIsole(t *testing.T) {
	b := newBench(t)
	b.login(password, 204)
	b.call("GET", "/api/voice?all=1", "", 200, nil)
	b.call("GET", "/api/voice?desk=1", "", 200, nil)
	b.call("POST", "/api/devices", `{"id":"A","label":"Awa","lone_worker":3}`, 400, nil)
	b.call("POST", "/api/devices", `{"id":"A","label":"Awa","lone_worker":30}`, 201, nil)
	var got state
	b.call("GET", "/api/state", "", 200, &got)
	if got.Devices[0].LoneWorker != 30 || got.Rules.Battery != 15 || got.Rules.Offline != 15 || len(got.Alerts) != 0 {
		t.Errorf("état : %+v %+v", got.Devices[0], got.Rules)
	}
	b.call("PUT", "/api/rules", `{"battery":15,"offline":0,"stop":0,"speed":0,"start":"7:00","end":"19:00"}`, 400, nil)
	b.call("PUT", "/api/rules", `{"battery":15,"offline":0,"stop":0,"speed":0,"start":"07:00","end":""}`, 400, nil)
	b.call("PUT", "/api/rules", `{"battery":20,"offline":0,"stop":45,"speed":90,"start":"","end":""}`, 204, nil)

	b.hub.Connect(&hub.Session{Device: "A", Label: "Awa"}, nopPeer{}, func() {})
	b.power.Set("A", proto.Battery{Level: 18})
	b.call("PUT", "/api/rules", `{"battery":20,"offline":0,"stop":45,"speed":90,"start":"","end":""}`, 204, nil) // relance la vérification
	b.call("GET", "/api/state", "", 200, &got)
	if len(got.Alerts) != 1 || got.Alerts[0].Kind != watch.Battery || got.Alerts[0].Value != 18 || got.Rules.Stop != 45 {
		t.Fatalf("alertes : %+v %+v", got.Alerts, got.Rules)
	}
	b.call("POST", "/api/alerts/99/seen", "", 404, nil)
	b.call("POST", fmt.Sprintf("/api/alerts/%d/seen", got.Alerts[0].ID), "", 204, nil)
	b.call("GET", "/api/state", "", 200, &got)
	if got.Alerts[0].SeenBy != "admin" {
		t.Errorf("vue : %+v", got.Alerts[0])
	}
}

type nopPeer struct{}

func (nopPeer) Control(proto.Message) {}
func (nopPeer) Voice(proto.Frame)     {}
func (nopPeer) Close(string)          {}

func TestTrajet(t *testing.T) {
	b := newBench(t)
	b.login(password, 204)
	b.call("POST", "/api/devices", `{"id":"A","label":"Awa"}`, 201, nil)
	for _, lat := range []float64{14.700, 14.701, 14.702} {
		b.where.Set("A", proto.Position{Lat: lat, Lon: -17.4, Accuracy: 5})
		time.Sleep(1100 * time.Millisecond) // une position par seconde au plus : l'heure est à la seconde
	}
	now := time.Now().UTC()
	span := fmt.Sprintf("?from=%s&to=%s", now.Add(-time.Hour).Format(time.RFC3339), now.Add(time.Minute).Format(time.RFC3339))
	var got []trail.Point
	b.call("GET", "/api/devices/A/track"+span, "", 200, &got)
	if len(got) != 3 || got[2].Lat != 14.702 {
		t.Fatalf("trajet : %+v", got)
	}
	b.call("GET", "/api/devices/Z/track"+span, "", 404, nil)
	b.call("GET", "/api/devices/A/track?from=hier", "", 400, nil)
	b.call("GET", fmt.Sprintf("/api/devices/A/track?from=%s&to=%s", now.AddDate(0, 0, -8).Format(time.RFC3339), now.Format(time.RFC3339)), "", 400, nil)
}

func TestZonesDansLaConsole(t *testing.T) {
	b := newBench(t)
	b.login(password, 204)
	zone := `{"name":"Dépôt","kind":"forbidden","points":[[14.70,-17.45],[14.71,-17.45],[14.71,-17.44]],"all":false,"groups":[1]}`
	var added store.Zone
	b.call("POST", "/api/zones", zone, 201, &added)
	b.call("POST", "/api/zones", zone, 400, nil) // même nom
	b.call("PUT", "/api/zones/9", zone, 404, nil)
	b.call("PUT", fmt.Sprintf("/api/zones/%d", added.ID), `{"name":"Dépôt","kind":"site","points":[[14.70,-17.45],[14.71,-17.45],[14.71,-17.44]],"all":true}`, 204, nil)
	var got state
	b.call("GET", "/api/state", "", 200, &got)
	if len(got.Zones) != 1 || got.Zones[0].Kind != store.Site || !got.Zones[0].All || len(got.Zones[0].Groups) != 0 {
		t.Fatalf("zones : %+v", got.Zones)
	}
	b.call("DELETE", fmt.Sprintf("/api/zones/%d", added.ID), "", 204, nil)
	b.call("GET", "/api/state", "", 200, &got)
	if len(got.Zones) != 0 {
		t.Fatalf("zone non supprimée : %+v", got.Zones)
	}
}

func TestRapport(t *testing.T) {
	b := newBench(t)
	b.login(password, 204)
	b.call("POST", "/api/devices", `{"id":"A","label":"Awa","groups":[1]}`, 201, nil)
	b.call("POST", "/api/groups", `{"name":"Nuit"}`, 201, nil)
	b.call("POST", "/api/devices", `{"id":"B","label":"Binta","groups":[2]}`, 201, nil)
	s := &hub.Session{Device: "A", Label: "Awa", Allowed: []uint16{1}}
	b.hub.Connect(s, &peer{}, func() {})
	b.alarms.Raise(s, "cle", "lone_worker")
	b.where.Set("A", proto.Position{Lat: 14.700, Lon: -17.4, Accuracy: 5, Age: 2})
	b.where.Set("A", proto.Position{Lat: 14.701, Lon: -17.4, Accuracy: 5})
	b.power.Set("A", proto.Battery{Level: 5})
	b.call("PUT", "/api/rules", `{"battery":15,"offline":0,"stop":0,"speed":0,"start":"","end":""}`, 204, nil) // lève l'alerte
	b.power.Set("A", proto.Battery{Level: 80})
	b.call("PUT", "/api/rules", `{"battery":15,"offline":0,"stop":0,"speed":0,"start":"","end":""}`, 204, nil) // la finit

	today := time.Now().UTC().Format(time.DateOnly)
	var got report
	b.call("GET", "/api/report?from="+today+"&to="+today+"&group=1", "", 200, &got)
	if len(got.Devices) != 1 || got.Devices[0].ID != "A" || got.Devices[0].SOS != 1 || got.Devices[0].Alerts != 1 {
		t.Fatalf("rapport : %+v", got)
	}
	if m := got.Devices[0].Meters; m < 100 || m > 120 {
		t.Errorf("distance : %.0f m", m)
	}
	if len(got.Alarms) != 1 || got.Alarms[0].Reason != "lone_worker" || len(got.Alerts) != 1 || got.Alerts[0].Ended.IsZero() {
		t.Errorf("SOS et alertes : %+v %+v", got.Alarms, got.Alerts)
	}
	b.call("GET", "/api/report?from="+today+"&to="+today, "", 200, &got)
	if len(got.Devices) != 2 {
		t.Errorf("toutes les radios : %+v", got.Devices)
	}
	b.call("GET", "/api/report?from=2026-01-01&to=2026-12-31", "", 400, nil)
	b.call("GET", "/api/report?from="+today+"&to=2020-01-01", "", 400, nil)
}

func TestPointsDInteret(t *testing.T) {
	b := newBench(t)
	b.login(password, 204)
	var added store.POI
	b.call("POST", "/api/pois", `{"name":"Hôpital Principal","lat":14.66,"lon":-17.43}`, 201, &added)
	b.call("POST", "/api/pois", `{"name":"","lat":14.66,"lon":-17.43}`, 400, nil)
	b.call("POST", "/api/pois", `{"name":"Nulle part","lat":95,"lon":0}`, 400, nil)
	b.call("PUT", fmt.Sprintf("/api/pois/%d", added.ID), `{"name":"Hôpital","lat":14.66,"lon":-17.43}`, 204, nil)
	b.call("PUT", "/api/pois/99", `{"name":"Hôpital","lat":14.66,"lon":-17.43}`, 404, nil)
	var got state
	b.call("GET", "/api/state", "", 200, &got)
	if len(got.POIs) != 1 || got.POIs[0].Name != "Hôpital" {
		t.Fatalf("points : %+v", got.POIs)
	}
	b.call("DELETE", fmt.Sprintf("/api/pois/%d", added.ID), "", 204, nil)
	b.call("GET", "/api/state", "", 200, &got)
	if len(got.POIs) != 0 {
		t.Fatalf("point non supprimé : %+v", got.POIs)
	}
	var stats struct{ Days []struct{ Day string } }
	b.call("GET", "/api/stats?from=2026-12-01&to=2026-12-07", "", 200, &stats)
	if len(stats.Days) != 7 || stats.Days[0].Day != "2026-12-01" {
		t.Errorf("statistiques : %+v", stats)
	}
	b.call("GET", "/api/stats?from=2026-12-07&to=2026-12-01", "", 400, nil)
}

func TestJournalDesAcces(t *testing.T) {
	b := newBench(t)
	b.login("faux", 403)
	b.login(password, 204)
	b.call("POST", "/api/groups", `{"name":"Sécurité"}`, 201, nil)
	b.call("GET", "/api/voice?group=1", "", 200, nil)
	from := url.QueryEscape(time.Now().Add(-time.Hour).Format(time.RFC3339))
	to := url.QueryEscape(time.Now().Add(time.Hour).Format(time.RFC3339))
	var got auditPageReply
	b.call("GET", "/api/audit?from="+from+"&to="+to, "", 200, &got)
	actions := []string{}
	for _, e := range got.Entries {
		actions = append(actions, e.Action)
	}
	want := []string{"écoute en direct", "ajout groupe", "connexion", "mot de passe refusé"}
	if !slices.Equal(actions, want) || got.More {
		t.Fatalf("journal : %v, attendu %v", actions, want)
	}
	if got.Entries[0].User != "admin" || !strings.HasPrefix(got.Entries[0].Target, "Général") || got.Entries[0].Addr == "" {
		t.Errorf("ligne : %+v", got.Entries[0])
	}
	// La consultation elle-même est notée.
	b.call("GET", "/api/audit?from="+from+"&to="+to+"&q=journal", "", 200, &got)
	if len(got.Entries) != 1 || got.Entries[0].Action != "consultation journal des accès" {
		t.Errorf("consultation non notée : %+v", got.Entries)
	}
	b.call("GET", "/api/audit?from=hier&to="+to, "", 400, nil)
}

// Changer l'icône d'une radio ne concerne que la console : la radio reste connectée.
func TestUsageSansReconnexion(t *testing.T) {
	b := newBench(t)
	b.login(password, 204)
	b.call("POST", "/api/devices", `{"id":"A","label":"Awa","groups":[1],"usage":"fusée"}`, 400, nil)
	b.call("POST", "/api/devices", `{"id":"A","label":"Awa","groups":[1]}`, 201, nil)
	p := b.connect("A")
	b.call("PUT", "/api/devices/A", `{"label":"Awa","groups":[1],"usage":"moto"}`, 204, nil)
	var got state
	b.call("GET", "/api/state", "", 200, &got)
	if got.Devices[0].Usage != "moto" || p.closed != "" {
		t.Errorf("usage : %+v, coupée : %q", got.Devices[0], p.closed)
	}
}

func TestEmployesEtAffectation(t *testing.T) {
	b := newBench(t)
	b.login(password, 204)
	b.call("POST", "/api/devices", `{"id":"A","label":"Radio 1","groups":[1]}`, 201, nil)
	p := b.connect("A")
	var awa store.Employee
	b.call("POST", "/api/employees", `{"name":"Awa","role":"Agent","phone":"77"}`, 201, &awa)
	b.call("PUT", "/api/devices/A/holder", fmt.Sprintf(`{"employee":%d}`, awa.ID), 204, nil)
	if _, _, err := b.store.RaiseAlarm(store.Alarm{Key: "k", Device: "A", Label: "Radio 1", RaisedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	b.call("PUT", "/api/devices/A/holder", `{"place":{"name":"Entrepôt","client":"Alpha"}}`, 204, nil)
	var got state
	b.call("GET", "/api/state", "", 200, &got)
	if p.closed != "" {
		t.Error("une affectation ne doit pas couper la radio")
	}
	if d := got.Devices[0]; d.Employee != 0 || d.Place == nil || d.Place.Name != "Entrepôt" || len(got.Employees) != 1 {
		t.Errorf("affectation : %+v", d)
	}
	if got.Alarms[0].Holder != "Awa" {
		t.Errorf("le SOS garde le porteur du moment : %+v", got.Alarms[0])
	}
	b.call("PUT", fmt.Sprintf("/api/employees/%d", awa.ID), `{"name":"Awa Ndiaye"}`, 204, nil)
	b.call("DELETE", fmt.Sprintf("/api/employees/%d", awa.ID), "", 204, nil)
	b.call("DELETE", fmt.Sprintf("/api/employees/%d", awa.ID), "", 404, nil)
	b.call("PUT", "/api/devices/A/holder", `{}`, 204, nil)

	var op tokenlessUser
	b.call("POST", "/api/users", `{"user":"op","operator":true}`, 201, &op)
	w := b.call("POST", "/api/login", `{"user":"op","password":"`+op.Password+`"}`, 204, nil)
	b.cookie = w.Result().Cookies()[0]
	b.call("POST", "/api/employees", `{"name":"X"}`, 403, nil)
	b.call("PUT", "/api/devices/A/holder", `{}`, 403, nil)
}

type tokenlessUser struct {
	Password string `json:"password"`
}
