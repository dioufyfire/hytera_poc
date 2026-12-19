package admin

import (
	"net/http"

	"github.com/dioufyfire/hytera_poc/server/internal/store"
)

type passwordReply struct {
	Password string `json:"password"`
}

func (a *API) listUsers(w http.ResponseWriter, _ *http.Request, _ string) error {
	reply(w, http.StatusOK, a.store.Users())
	return nil
}

func describe(u store.User) string {
	if u.Operator {
		return u.User + ", opérateur"
	}
	return u.User + ", administrateur"
}

func (a *API) addUser(w http.ResponseWriter, r *http.Request, user string) error {
	var in store.User
	if err := read(w, r, &in); err != nil {
		return err
	}
	password, err := a.store.AddUser(in)
	if err != nil {
		return err
	}
	a.audit(r, user, "ajout compte", describe(in))
	reply(w, http.StatusCreated, passwordReply{password})
	return nil
}

// other renvoie le compte visé. Personne ne change ses propres droits, pour ne pas s'enfermer dehors.
func other(r *http.Request, user string) (string, error) {
	name := r.PathValue("user")
	if name == user {
		return "", store.InvalidError("demander à un autre administrateur de modifier votre compte")
	}
	return name, nil
}

func (a *API) setUser(w http.ResponseWriter, r *http.Request, user string) error {
	name, err := other(r, user)
	if err != nil {
		return err
	}
	var in store.User
	if err := read(w, r, &in); err != nil {
		return err
	}
	if err := a.store.SetOperator(name, in.Operator); err != nil {
		return err
	}
	a.audit(r, user, "droits du compte", describe(store.User{User: name, Operator: in.Operator}))
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *API) resetPassword(w http.ResponseWriter, r *http.Request, user string) error {
	name, err := other(r, user)
	if err != nil {
		return err
	}
	password, err := a.store.ResetPassword(name)
	if err != nil {
		return err
	}
	a.sessions.closeAll(name)
	a.audit(r, user, "nouveau mot de passe", name)
	reply(w, http.StatusOK, passwordReply{password})
	return nil
}

func (a *API) removeUser(w http.ResponseWriter, r *http.Request, user string) error {
	name, err := other(r, user)
	if err != nil {
		return err
	}
	if err := a.store.RemoveUser(name); err != nil {
		return err
	}
	a.sessions.closeAll(name)
	a.audit(r, user, "suppression compte", name)
	w.WriteHeader(http.StatusNoContent)
	return nil
}
