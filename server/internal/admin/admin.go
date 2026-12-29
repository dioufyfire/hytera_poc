// Package admin est l'API de la console web : connexion des administrateurs, radios et groupes.
// Elle est décrite dans docs/API_CONSOLE.md.
package admin

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/alarm"
	"github.com/dioufyfire/hytera_poc/server/internal/audit"
	"github.com/dioufyfire/hytera_poc/server/internal/battery"
	"github.com/dioufyfire/hytera_poc/server/internal/duty"
	"github.com/dioufyfire/hytera_poc/server/internal/history"
	"github.com/dioufyfire/hytera_poc/server/internal/hub"
	"github.com/dioufyfire/hytera_poc/server/internal/journal"
	"github.com/dioufyfire/hytera_poc/server/internal/message"
	"github.com/dioufyfire/hytera_poc/server/internal/nearby"
	"github.com/dioufyfire/hytera_poc/server/internal/position"
	"github.com/dioufyfire/hytera_poc/server/internal/proto"
	"github.com/dioufyfire/hytera_poc/server/internal/stats"
	"github.com/dioufyfire/hytera_poc/server/internal/store"
	"github.com/dioufyfire/hytera_poc/server/internal/trail"
	"github.com/dioufyfire/hytera_poc/server/internal/update"
	"github.com/dioufyfire/hytera_poc/server/internal/watch"
)

const maxBody = 64 << 10

type API struct {
	store    *store.Store
	hub      *hub.Hub
	alarms   *alarm.Center
	where    *position.Tracker
	power    *battery.Tracker
	messages *message.Center
	history  *history.Recorder
	journal  *journal.Journal
	access   *audit.Log // journal des accès, gardé un an
	duty     *duty.Tracker
	stats    *stats.Counter
	updates  *update.Center
	alerts   *watch.Center
	tracks   *trail.Log
	nearby   *nearby.Center // nil : pas de localisation sans GPS
	voice    Voice
	log      *slog.Logger
	sessions *sessions
	logins   *limiter // par adresse
	codes    *limiter // codes de double authentification, par compte
	proxy    bool     // derrière un proxy : l'adresse du client est dans X-Forwarded-For
}

func New(st *store.Store, h *hub.Hub, alarms *alarm.Center, positions *position.Tracker, batteries *battery.Tracker, messages *message.Center, past *history.Recorder, lines *journal.Journal, access *audit.Log, counts *stats.Counter, updates *update.Center, alerts *watch.Center, tracks *trail.Log, voice Voice, behindProxy bool, log *slog.Logger) *API {
	return &API{store: st, hub: h, alarms: alarms, where: positions, power: batteries, messages: messages, history: past, journal: lines, access: access, stats: counts, updates: updates, alerts: alerts, tracks: tracks, voice: voice, log: log, sessions: newSessions(), logins: newLimiter(), codes: newLimiter(), proxy: behindProxy,
		duty: duty.New(st, time.Now)}
}

// Duty partage le suivi du service avec le serveur des radios. À appeler avant Handler.
func (a *API) Duty(t *duty.Tracker) { a.duty = t }

// Nearby donne le suivi de la localisation sans GPS. À appeler avant Handler.
func (a *API) Nearby(n *nearby.Center) { a.nearby = n }

func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/login", a.login)
	mux.HandleFunc("POST /api/logout", a.logout)
	mux.HandleFunc("GET /api/brand", a.showBrand) // avant la connexion, pour la page d'accueil
	mux.HandleFunc("GET /api/brand/logo", a.showLogo)
	for pattern, h := range map[string]handler{
		"GET /api/state":              a.state,
		"POST /api/password":          a.password,
		"GET /api/voice":              a.openVoice,
		"GET /api/messages":           a.listMessages,
		"POST /api/messages":          a.sendMessage,
		"GET /api/history":            a.listHistory,
		"GET /api/history/{id}/audio": a.playHistory,
		"GET /api/events":             a.events,
		"GET /api/alarms":             a.listAlarms,
		"POST /api/alarms/{id}/ack":   a.ackAlarm,
		"POST /api/alerts/{id}/seen":  a.seeAlert,
		"GET /api/devices/{id}/track": a.showTrack,
		"GET /api/report":             a.showReport,
	} {
		mux.HandleFunc(pattern, a.private(false, h))
	}
	for pattern, h := range map[string]handler{ // refusé aux opérateurs
		"POST /api/devices":               a.addDevice,
		"PUT /api/devices/{id}":           a.setDevice,
		"DELETE /api/devices/{id}":        a.removeDevice,
		"POST /api/devices/{id}/token":    a.renewToken,
		"PUT /api/devices/{id}/holder":    a.assignDevice,
		"POST /api/employees":             a.addEmployee,
		"PUT /api/employees/{id}":         a.setEmployee,
		"DELETE /api/employees/{id}":      a.removeEmployee,
		"POST /api/groups":                a.addGroup,
		"PUT /api/groups/{id}":            a.renameGroup,
		"DELETE /api/groups/{id}":         a.removeGroup,
		"PUT /api/console":                a.setConsole,
		"PUT /api/recording":              a.setRecording,
		"PUT /api/rules":                  a.setRules,
		"GET /api/nearby":                 a.showNearby,
		"PUT /api/nearby":                 a.setNearby,
		"POST /api/zones":                 a.addZone,
		"PUT /api/zones/{id}":             a.setZone,
		"DELETE /api/zones/{id}":          a.removeZone,
		"POST /api/pois":                  a.addPOI,
		"PUT /api/pois/{id}":              a.setPOI,
		"DELETE /api/pois/{id}":           a.removePOI,
		"GET /api/app":                    a.showApp,
		"PUT /api/app":                    a.publishApp,
		"DELETE /api/app":                 a.withdrawApp,
		"PUT /api/brand":                  a.setBrand,
		"PUT /api/brand/logo":             a.setLogo,
		"DELETE /api/brand/logo":          a.removeLogo,
		"GET /api/logs":                   a.listLogs,
		"GET /api/audit":                  a.listAudit,
		"GET /api/stats":                  a.showStats,
		"GET /api/users":                  a.listUsers,
		"POST /api/users":                 a.addUser,
		"PUT /api/users/{user}":           a.setUser,
		"DELETE /api/users/{user}":        a.removeUser,
		"POST /api/users/{user}/password": a.resetPassword,
	} {
		mux.HandleFunc(pattern, a.private(true, h))
	}
	mux.HandleFunc("POST /api/second-factor/setup", a.private(false, a.setupSecondFactor))
	mux.HandleFunc("POST /api/second-factor", a.private(false, a.enableSecondFactor))
	mux.HandleFunc("POST /api/second-factor/disable", a.private(false, a.disableSecondFactor))
	mux.HandleFunc("POST /api/second-factor/later", a.private(false, a.skipSecondFactor))
	mux.HandleFunc("DELETE /api/users/{user}/second-factor", a.private(true, a.removeSecondFactor))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		fail(w, http.StatusNotFound, "adresse inconnue")
	})
	// Refuse les requêtes envoyées par un autre site avec le cookie de l'administrateur.
	return http.NewCrossOriginProtection().Handler(mux)
}

// handler répond à une demande du compte user.
type handler func(w http.ResponseWriter, r *http.Request, user string) error

// private réserve une adresse aux comptes connectés, ou aux seuls administrateurs, et traduit les erreurs.
func (a *API) private(adminOnly bool, h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := a.user(r)
		if !ok {
			fail(w, http.StatusUnauthorized, "connexion nécessaire")
			return
		}
		if adminOnly && user.Operator {
			fail(w, http.StatusForbidden, "réservé aux administrateurs")
			return
		}
		err := h(w, r, user.User)
		var invalid store.InvalidError
		switch {
		case err == nil:
		case errors.As(err, &invalid):
			fail(w, http.StatusBadRequest, invalid.Error())
		case errors.Is(err, store.ErrNotFound):
			fail(w, http.StatusNotFound, err.Error())
		case errors.Is(err, store.ErrExists):
			fail(w, http.StatusConflict, err.Error())
		default:
			a.log.Error("console", "err", err)
			fail(w, http.StatusInternalServerError, "erreur du serveur, modification non enregistrée")
		}
	}
}

// audit garde la trace d'une consultation ou d'une modification dans le journal des accès (un an).
// Le journal du serveur, lui, reste celui du fonctionnement technique : rien n'y est écrit deux fois.
func (a *API) audit(r *http.Request, user, action string, target any) {
	a.access.Add(user, action, target, a.client(r))
}

// --- État ---

type deviceState struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Priority int      `json:"priority"`
	Groups   []uint16 `json:"groups"`
	Disabled bool     `json:"disabled"`
	Online   bool     `json:"online"`
	Group    uint16   `json:"group"` // groupe écouté, 0 : aucun
	Talking  bool     `json:"talking"`

	NoLocation bool               `json:"no_location"`
	OffDuty    bool               `json:"off_duty"` // l'agent s'est mis hors service sur sa radio
	Locating   bool               `json:"locating"` // localisation active maintenant (sinon : coupée, hors service ou hors des heures)
	LoneWorker int                `json:"lone_worker"`
	Usage      string             `json:"usage"`
	Position   *position.Position `json:"position,omitempty"` // dernière connue
	Battery    *battery.State     `json:"battery,omitempty"`  // dernier niveau annoncé

	Employee int          `json:"employee,omitempty"` // affectée à cet employé
	Place    *store.Place `json:"place,omitempty"`    // ou à cet emplacement fixe
}

type state struct {
	User     string `json:"user"`
	Operator bool   `json:"operator"` // droits réduits
	// Double authentification du compte : active, à proposer, et codes de secours restants.
	SecondFactor bool `json:"second_factor"`
	AskSecond    bool `json:"ask_second_factor"`
	Recovery     int  `json:"recovery_left"`

	Console store.Console `json:"console"`
	Groups  []store.Group `json:"groups"`
	Devices []deviceState `json:"devices"`
	Alarms  []alarmState  `json:"alarms"` // en cours, la plus récente d'abord
	Alerts  []watch.Alert `json:"alerts"` // alertes automatiques en cours, la plus récente d'abord
	Rules   store.Rules   `json:"rules"`
	Zones   []store.Zone  `json:"zones"`
	POIs    []store.POI   `json:"pois"`

	Employees []store.Employee `json:"employees"`
	// Change avec chaque message : la console relit alors GET /api/messages.
	Messages  int             `json:"messages"`
	History   int64           `json:"history"` // de même avec GET /api/history
	Recording store.Recording `json:"recording"`
	// Clé de la carte Google, quand la localisation sans GPS est activée. Le navigateur en a besoin.
	GoogleMap string `json:"google_map,omitempty"`
}

func (a *API) state(w http.ResponseWriter, _ *http.Request, user string) error {
	online := a.hub.Online()
	me, _ := a.store.User(user)
	out := state{User: user, Operator: me.Operator, SecondFactor: me.SecondFactor, AskSecond: me.AskSecond, Recovery: me.Recovery, Console: a.store.Console(), Groups: a.store.Groups(), Devices: []deviceState{}, Alarms: a.alarmStates(true), Alerts: a.alerts.Active(), Rules: a.store.Rules(), Zones: a.store.Zones(), POIs: a.store.POIs(), Messages: a.messages.Revision(),
		History: a.history.Revision(), Recording: a.store.Recording()}
	if n := a.store.Nearby(); n.Enabled {
		out.GoogleMap = n.MapKey
	}
	if out.Zones == nil {
		out.Zones = []store.Zone{}
	}
	if out.Employees = a.store.Employees(); out.Employees == nil {
		out.Employees = []store.Employee{}
	}
	if out.POIs == nil {
		out.POIs = []store.POI{}
	}
	for _, d := range a.store.Devices() {
		s, ok := online[d.ID]
		if d.Groups == nil {
			d.Groups = []uint16{}
		}
		v := deviceState{
			ID: d.ID, Label: d.Label, Priority: d.Priority, Groups: d.Groups, Disabled: d.Disabled,
			Online: ok, Group: s.Group, Talking: s.Talking, NoLocation: d.NoLocation, LoneWorker: d.LoneWorker, Usage: d.Usage, Battery: a.power.Get(d.ID),
			OffDuty: a.duty.Off(d.ID), Locating: a.duty.Locating(d),
			Employee: d.Employee, Place: d.Place,
		}
		if v.Locating {
			v.Position = a.where.Get(d.ID)
		}
		out.Devices = append(out.Devices, v)
	}
	reply(w, http.StatusOK, out)
	return nil
}

// --- Radios ---

type deviceInput struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Priority int      `json:"priority"`
	Groups   []uint16 `json:"groups"`
	Disabled bool     `json:"disabled"`

	NoLocation bool `json:"no_location"`
	LoneWorker int  `json:"lone_worker"`

	Usage string `json:"usage"`
}

type tokenReply struct {
	Token string `json:"token"`
}

func (a *API) addDevice(w http.ResponseWriter, r *http.Request, user string) error {
	var in deviceInput
	if err := read(w, r, &in); err != nil {
		return err
	}
	token, err := a.store.AddDevice(store.Device{
		ID: in.ID, Label: in.Label, Priority: in.Priority, Groups: in.Groups, Disabled: in.Disabled,
		NoLocation: in.NoLocation, LoneWorker: in.LoneWorker, Usage: in.Usage,
	})
	if err != nil {
		return err
	}
	a.audit(r, user, "ajout radio", in.ID)
	reply(w, http.StatusCreated, tokenReply{token})
	return nil
}

func (a *API) setDevice(w http.ResponseWriter, r *http.Request, user string) error {
	var in deviceInput
	if err := read(w, r, &in); err != nil {
		return err
	}
	id := r.PathValue("id")
	before, active := a.store.Settings(id)
	err := a.store.SetDevice(store.Device{
		ID: id, Label: in.Label, Priority: in.Priority, Groups: in.Groups, Disabled: in.Disabled,
		NoLocation: in.NoLocation, LoneWorker: in.LoneWorker, Usage: in.Usage,
	})
	if err != nil {
		return err
	}
	a.audit(r, user, "modification radio", id)
	if after, ok := a.store.Settings(id); !ok {
		a.hub.Kick(id, proto.ErrAuth)
	} else if active && !after.Equal(before) {
		a.hub.Kick(id, proto.ErrUpdated)
	}
	if in.NoLocation {
		a.where.Forget(id)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *API) renewToken(w http.ResponseWriter, r *http.Request, user string) error {
	id := r.PathValue("id")
	token, err := a.store.RenewToken(id)
	if err != nil {
		return err
	}
	a.audit(r, user, "nouveau jeton", id)
	a.hub.Kick(id, proto.ErrAuth)
	reply(w, http.StatusOK, tokenReply{token})
	return nil
}

func (a *API) removeDevice(w http.ResponseWriter, r *http.Request, user string) error {
	id := r.PathValue("id")
	if err := a.store.RemoveDevice(id); err != nil {
		return err
	}
	a.audit(r, user, "suppression radio", id)
	a.messages.Forget(id)
	a.hub.Kick(id, proto.ErrAuth)
	a.where.Forget(id)
	a.power.Forget(id)
	a.duty.Forget(id)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// --- Groupes ---

type groupInput struct {
	Name string `json:"name"`
}

func (a *API) addGroup(w http.ResponseWriter, r *http.Request, user string) error {
	var in groupInput
	if err := read(w, r, &in); err != nil {
		return err
	}
	g, err := a.store.AddGroup(in.Name)
	if err != nil {
		return err
	}
	a.audit(r, user, "ajout groupe", g.ID)
	reply(w, http.StatusCreated, g)
	return nil
}

func (a *API) renameGroup(w http.ResponseWriter, r *http.Request, user string) error {
	var in groupInput
	if err := read(w, r, &in); err != nil {
		return err
	}
	id, err := groupID(r)
	if err != nil {
		return err
	}
	members := a.members(id)
	if err := a.store.RenameGroup(id, in.Name); err != nil {
		return err
	}
	a.audit(r, user, "modification groupe", id)
	a.refresh(members)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *API) removeGroup(w http.ResponseWriter, r *http.Request, user string) error {
	id, err := groupID(r)
	if err != nil {
		return err
	}
	members := a.members(id)
	if err := a.store.RemoveGroup(id); err != nil {
		return err
	}
	a.audit(r, user, "suppression groupe", id)
	a.refresh(members)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func groupID(r *http.Request) (uint16, error) {
	id, err := strconv.ParseUint(r.PathValue("id"), 10, 16)
	if err != nil {
		return 0, store.ErrNotFound
	}
	return uint16(id), nil
}

// members donne les radios qui ont accès à un groupe.
func (a *API) members(group uint16) []string {
	var out []string
	for _, d := range a.store.Devices() {
		for _, g := range d.Groups {
			if g == group {
				out = append(out, d.ID)
			}
		}
	}
	return out
}

// refresh fait reconnecter des radios pour qu'elles reçoivent leurs nouveaux groupes.
func (a *API) refresh(devices []string) {
	for _, id := range devices {
		a.hub.Kick(id, proto.ErrUpdated)
	}
}

// --- JSON ---

func read(w http.ResponseWriter, r *http.Request, into any) error {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	d.DisallowUnknownFields()
	if d.Decode(into) != nil {
		return store.InvalidError("demande illisible")
	}
	return nil
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, message string) {
	reply(w, status, map[string]string{"error": message})
}
