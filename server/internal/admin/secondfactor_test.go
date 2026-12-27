package admin

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/store"
	"github.com/dioufyfire/hytera_poc/server/internal/totp"
)

// signIn se connecte avec un code facultatif et garde le cookie, s'il y en a un.
func (b *bench) signIn(code string, status int) (cookie *http.Cookie) {
	b.t.Helper()
	b.cookie = nil
	w := b.call("POST", "/api/login", `{"user":"admin","password":"`+password+`","code":"`+code+`"}`, status, nil)
	if got := w.Result().Cookies(); len(got) > 0 {
		b.cookie = got[0]
	}
	return b.cookie
}

// later donne le code de la période suivante : celui de maintenant a déjà servi.
func later(t *testing.T, secret string) string {
	c, err := totp.Code(secret, time.Now().Add(30*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func (b *bench) enable() (secret string, recovery []string) {
	b.t.Helper()
	var setup setupReply
	b.call("POST", "/api/second-factor/setup", "", 200, &setup)
	code, err := totp.Code(setup.Secret, time.Now())
	if err != nil {
		b.t.Fatal(err)
	}
	b.call("POST", "/api/second-factor", `{"password":"faux","code":"`+code+`"}`, 403, nil)
	b.call("POST", "/api/second-factor", `{"password":"`+password+`","code":"12"}`, 400, nil)
	var got recoveryReply
	b.call("POST", "/api/second-factor", `{"password":"`+password+`","code":"`+code+`"}`, 200, &got)
	return setup.Secret, got.Recovery
}

func TestDoubleAuthentification(t *testing.T) {
	b := newBench(t)
	other := b.signIn("", 204)
	b.signIn("", 204)
	var got state
	b.call("GET", "/api/state", "", 200, &got)
	if got.SecondFactor || !got.AskSecond {
		t.Errorf("au départ, elle doit être proposée : %+v", got)
	}
	b.call("POST", "/api/second-factor", `{"password":"`+password+`","code":"123456"}`, 400, nil) // sans clé préparée
	secret, recovery := b.enable()
	if len(recovery) != 10 {
		t.Fatalf("codes de secours : %v", recovery)
	}
	b.call("GET", "/api/state", "", 200, &got) // cette connexion reste ouverte
	if !got.SecondFactor || got.AskSecond || got.Recovery != 10 {
		t.Errorf("après activation : %+v", got)
	}
	b.cookie = other
	b.call("GET", "/api/state", "", 401, nil) // pas les autres, ouvertes sans code

	// Le mot de passe seul ne suffit plus.
	if b.signIn("", 200) != nil {
		t.Fatal("connexion ouverte sans code")
	}
	if b.signIn("000", 403) != nil {
		t.Fatal("connexion ouverte avec un code faux")
	}
	code := later(t, secret)
	b.signIn(code, 204)
	b.call("GET", "/api/state", "", 200, nil)
	b.signIn(code, 403) // un code ne sert qu'une fois

	b.signIn(recovery[3], 204)
	b.signIn(recovery[3], 403)
	b.signIn(recovery[4], 204)
	b.call("GET", "/api/state", "", 200, &got)
	if got.Recovery != 8 {
		t.Errorf("codes de secours restants : %d", got.Recovery)
	}

	b.call("POST", "/api/second-factor/disable", `{"password":"`+password+`","code":"000000"}`, 403, nil)
	b.call("POST", "/api/second-factor/disable", `{"password":"`+password+`","code":"`+recovery[5]+`"}`, 204, nil)
	b.signIn("", 204)
	b.call("GET", "/api/state", "", 200, &got)
	if got.SecondFactor || got.AskSecond {
		t.Errorf("après arrêt, elle ne doit pas être reproposée : %+v", got)
	}
}

func TestDoubleAuthentificationPlusTard(t *testing.T) {
	b := newBench(t)
	b.login(password, 204)
	b.call("POST", "/api/second-factor/later", "", 204, nil)
	b.login(password, 204)
	var got state
	b.call("GET", "/api/state", "", 200, &got)
	if got.AskSecond {
		t.Error("déjà proposée")
	}
	b.enable() // reste possible depuis le menu
}

// Redemander le code ne doit pas remettre les essais à zéro, ni une autre adresse en donner d'autres.
func TestTropDeCodes(t *testing.T) {
	b := newBench(t)
	b.login(password, 204)
	_, recovery := b.enable()
	for range maxFailures / 2 {
		b.signIn("", 200)
		b.signIn("000000", 403)
	}
	b.signIn("", 429)

	send := func(addr, code string, status int) {
		t.Helper()
		r := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"user":"admin","password":"`+password+`","code":"`+code+`"}`))
		r.RemoteAddr = addr
		w := httptest.NewRecorder()
		b.api.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("depuis %s : %d %s, attendu %d", addr, w.Code, w.Body, status)
		}
	}
	for range maxFailures / 2 {
		send("192.0.2.50:1", "000000", 403)
	}
	send("192.0.2.51:1", recovery[0], 429)
}

func TestRetirerLaDoubleAuthentification(t *testing.T) {
	b := newBench(t)
	b.login(password, 204)
	b.enable()
	b.call("DELETE", "/api/users/admin/second-factor", "", 400, nil) // le sien : avec son code
	if _, err := b.store.AddUser(store.User{User: "Awa"}); err != nil {
		t.Fatal(err)
	}
	if err := b.store.SetPassword("Awa", password); err != nil {
		t.Fatal(err)
	}
	w := b.call("POST", "/api/login", `{"user":"Awa","password":"`+password+`"}`, 204, nil)
	b.cookie = w.Result().Cookies()[0]
	var users []store.User
	b.call("GET", "/api/users", "", 200, &users)
	if !users[0].SecondFactor || users[1].SecondFactor {
		t.Errorf("comptes : %+v", users)
	}
	b.call("DELETE", "/api/users/admin/second-factor", "", 204, nil)
	b.signIn("", 204)
	var got state
	b.call("GET", "/api/state", "", 200, &got)
	if !got.AskSecond {
		t.Error("elle doit être proposée de nouveau, pour le nouveau téléphone")
	}
}
