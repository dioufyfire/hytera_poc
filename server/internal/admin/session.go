package admin

import (
	"crypto/rand"
	"crypto/sha256"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/store"
)

const (
	cookieName  = "pocpro_session"
	sessionTime = 12 * time.Hour

	maxFailures = 10 // mots de passe faux par adresse, avant blocage
	blockTime   = 5 * time.Minute
)

type session struct {
	user    string
	expires time.Time
	secret  string // double authentification en cours d'activation
}

// sessions garde les connexions en mémoire : un redémarrage du serveur déconnecte les administrateurs.
type sessions struct {
	mu  sync.Mutex
	all map[[32]byte]session // par empreinte du cookie
}

func newSessions() *sessions { return &sessions{all: map[[32]byte]session{}} }

func (s *sessions) open(w http.ResponseWriter, user string) {
	token := rand.Text()
	s.mu.Lock()
	for k, v := range s.all {
		if time.Now().After(v.expires) {
			delete(s.all, k)
		}
	}
	s.all[sha256.Sum256([]byte(token))] = session{user: user, expires: time.Now().Add(sessionTime)}
	s.mu.Unlock()
	setCookie(w, token, int(sessionTime.Seconds()))
}

func (s *sessions) user(r *http.Request) (string, bool) {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return "", false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.all[sha256.Sum256([]byte(c.Value))]
	return v.user, ok && time.Now().Before(v.expires)
}

func (s *sessions) close(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		s.mu.Lock()
		delete(s.all, sha256.Sum256([]byte(c.Value)))
		s.mu.Unlock()
	}
	setCookie(w, "", -1)
}

// closeAll déconnecte un administrateur partout.
func (s *sessions) closeAll(user string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.all {
		if v.user == user {
			delete(s.all, k)
		}
	}
}

// closeOthers déconnecte un compte partout, sauf ici.
func (s *sessions) closeOthers(r *http.Request, user string) {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return
	}
	here := sha256.Sum256([]byte(c.Value))
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.all {
		if v.user == user && k != here {
			delete(s.all, k)
		}
	}
}

// propose garde la clé d'une double authentification en attente de son premier code.
func (s *sessions) propose(r *http.Request, secret string) {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	k := sha256.Sum256([]byte(c.Value))
	if v, ok := s.all[k]; ok {
		v.secret = secret
		s.all[k] = v
	}
}

func (s *sessions) proposed(r *http.Request) string {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.all[sha256.Sum256([]byte(c.Value))].secret
}

func setCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: value, Path: "/api/", MaxAge: maxAge,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
}

// limiter bloque une adresse après trop de mots de passe faux.
type limiter struct {
	slots chan struct{} // vérifications simultanées, car chacune occupe un processeur

	mu  sync.Mutex
	bad map[string]failures
}

type failures struct {
	count int
	last  time.Time
}

func newLimiter() *limiter {
	return &limiter{slots: make(chan struct{}, 2), bad: map[string]failures{}}
}

// try compte l'essai comme faux d'avance, pour que des essais simultanés soient tous comptés.
func (l *limiter) try(addr string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	for k, f := range l.bad {
		if now.Sub(f.last) > blockTime {
			delete(l.bad, k)
		}
	}
	f := l.bad[addr]
	if f.count >= maxFailures {
		return false
	}
	l.bad[addr] = failures{f.count + 1, now}
	return true
}

func (l *limiter) succeed(addr string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.bad, addr)
}

func (a *API) client(r *http.Request) string {
	if a.proxy {
		// La dernière adresse est celle ajoutée par notre proxy ; les autres peuvent être inventées.
		list := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
		if last := strings.TrimSpace(list[len(list)-1]); last != "" {
			return last
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// user renvoie le compte connecté, avec ses droits actuels. ok est faux s'il a été supprimé entre-temps.
func (a *API) user(r *http.Request) (u store.User, ok bool) {
	name, ok := a.sessions.user(r)
	if !ok {
		return u, false
	}
	return a.store.User(name)
}

// verify contrôle un mot de passe et répond elle-même en cas de refus.
func (a *API) verify(w http.ResponseWriter, r *http.Request, user, password string) bool {
	ok := a.checkPassword(w, r, user, password)
	if ok {
		a.logins.succeed(a.client(r))
	}
	return ok
}

// checkPassword fait comme verify, sans remettre les essais à zéro : il reste peut-être un code à vérifier.
func (a *API) checkPassword(w http.ResponseWriter, r *http.Request, user, password string) bool {
	addr := a.client(r)
	if !a.logins.try(addr) {
		a.access.Add(user, "connexion bloquée", "trop d'essais", addr)
		fail(w, http.StatusTooManyRequests, "trop d'essais, réessayer dans 5 minutes")
		return false
	}
	a.logins.slots <- struct{}{}
	ok := a.store.CheckAdmin(user, password)
	<-a.logins.slots
	if !ok {
		a.access.Add(user, "mot de passe refusé", "", addr)
		fail(w, http.StatusForbidden, "nom ou mot de passe incorrect")
		return false
	}
	return true
}

func (a *API) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		User     string `json:"user"`
		Password string `json:"password"`
		Code     string `json:"code"` // double authentification
	}
	if err := read(w, r, &in); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if !a.checkPassword(w, r, in.User, in.Password) {
		return
	}
	if u, _ := a.store.User(in.User); u.SecondFactor {
		if in.Code == "" {
			reply(w, http.StatusOK, map[string]bool{"second_factor": true}) // la console demande alors le code
			return
		}
		if !a.checkCode(w, r, in.User, in.Code) {
			return
		}
	}
	a.logins.succeed(a.client(r))
	a.sessions.open(w, in.User)
	a.audit(r, in.User, "connexion", "")
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) logout(w http.ResponseWriter, r *http.Request) {
	if user, ok := a.sessions.user(r); ok {
		a.audit(r, user, "déconnexion", "")
	}
	a.sessions.close(w, r)
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) password(w http.ResponseWriter, r *http.Request, user string) error {
	var in struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if err := read(w, r, &in); err != nil {
		return err
	}
	if !a.verify(w, r, user, in.Current) {
		return nil
	}
	if err := a.store.SetPassword(user, in.New); err != nil {
		return err
	}
	a.sessions.closeAll(user)
	a.sessions.open(w, user)
	a.audit(r, user, "changement de mot de passe", user)
	w.WriteHeader(http.StatusNoContent)
	return nil
}
