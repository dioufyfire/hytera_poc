package admin

import (
	"errors"
	"net/http"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/store"
	"github.com/dioufyfire/hytera_poc/server/internal/totp"
)

type setupReply struct {
	Secret string `json:"secret"`
	URI    string `json:"uri"` // contenu du QR code
}

type recoveryReply struct {
	Recovery []string `json:"recovery"`
}

// secondFactorInput confirme un changement : une session laissée ouverte ne suffit pas.
type secondFactorInput struct {
	Password string `json:"password"`
	Code     string `json:"code"`
}

// checkCode contrôle un code et répond elle-même en cas de refus. Les essais sont comptés par compte :
// qui connaît le mot de passe ne peut pas essayer tous les codes en changeant d'adresse.
func (a *API) checkCode(w http.ResponseWriter, r *http.Request, user, code string) bool {
	addr := a.client(r)
	if !a.codes.try(user) {
		a.access.Add(user, "connexion bloquée", "trop de codes faux", addr)
		fail(w, http.StatusTooManyRequests, "trop d'essais, réessayer dans 5 minutes")
		return false
	}
	recovery, err := a.store.UseCode(user, code, time.Now())
	switch {
	case errors.Is(err, store.ErrCode):
		a.access.Add(user, "code refusé", "", addr)
		fail(w, http.StatusForbidden, err.Error())
		return false
	case err != nil: // le code n'a pas pu être marqué comme utilisé
		a.log.Error("console", "err", err)
		fail(w, http.StatusInternalServerError, "erreur du serveur")
		return false
	}
	a.codes.succeed(user)
	if recovery {
		a.audit(r, user, "code de secours utilisé", user)
	}
	return true
}

// setupSecondFactor prépare une clé, gardée avec la connexion jusqu'à ce qu'un premier code la confirme.
func (a *API) setupSecondFactor(w http.ResponseWriter, r *http.Request, user string) error {
	secret := totp.NewSecret()
	a.sessions.propose(r, secret)
	issuer := a.store.Brand().Name
	if issuer == "" {
		issuer = "PoC Pro"
	}
	reply(w, http.StatusOK, setupReply{secret, totp.URI(secret, issuer, user)})
	return nil
}

func (a *API) enableSecondFactor(w http.ResponseWriter, r *http.Request, user string) error {
	var in secondFactorInput
	if err := read(w, r, &in); err != nil {
		return err
	}
	secret := a.sessions.proposed(r)
	if secret == "" {
		return store.InvalidError("recommencer l'activation depuis le début")
	}
	if !a.verify(w, r, user, in.Password) {
		return nil
	}
	recovery, err := a.store.EnableSecondFactor(user, secret, in.Code, time.Now())
	if err != nil {
		return err
	}
	a.sessions.closeOthers(r, user) // ouvertes sans code
	a.audit(r, user, "activation double authentification", user)
	reply(w, http.StatusOK, recoveryReply{recovery})
	return nil
}

func (a *API) disableSecondFactor(w http.ResponseWriter, r *http.Request, user string) error {
	var in secondFactorInput
	if err := read(w, r, &in); err != nil {
		return err
	}
	if !a.verify(w, r, user, in.Password) || !a.checkCode(w, r, user, in.Code) {
		return nil
	}
	if err := a.store.DisableSecondFactor(user, false); err != nil {
		return err
	}
	a.audit(r, user, "arrêt double authentification", user)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *API) skipSecondFactor(w http.ResponseWriter, _ *http.Request, user string) error {
	if err := a.store.SkipSecondFactor(user); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// removeSecondFactor dépanne un collègue qui a perdu son téléphone et ses codes de secours.
func (a *API) removeSecondFactor(w http.ResponseWriter, r *http.Request, user string) error {
	name, err := other(r, user)
	if err != nil {
		return err
	}
	if err := a.store.DisableSecondFactor(name, true); err != nil {
		return err
	}
	a.audit(r, user, "arrêt double authentification", name)
	w.WriteHeader(http.StatusNoContent)
	return nil
}
