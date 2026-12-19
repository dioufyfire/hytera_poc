package admin

import (
	"net/http"
	"strconv"

	"github.com/dioufyfire/hytera_poc/server/internal/store"
)

// zoneID lit l'identifiant d'une zone ou d'un point d'intérêt dans l'adresse.
func zoneID(r *http.Request) (int, error) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		return 0, store.ErrNotFound
	}
	return id, nil
}

func (a *API) addZone(w http.ResponseWriter, r *http.Request, user string) error {
	var in store.Zone
	if err := read(w, r, &in); err != nil {
		return err
	}
	z, err := a.store.AddZone(in)
	if err != nil {
		return err
	}
	a.audit(r, user, "ajout zone", z.Name)
	a.alerts.Check()
	reply(w, http.StatusCreated, z)
	return nil
}

func (a *API) setZone(w http.ResponseWriter, r *http.Request, user string) error {
	var in store.Zone
	if err := read(w, r, &in); err != nil {
		return err
	}
	id, err := zoneID(r)
	if err != nil {
		return err
	}
	in.ID = id
	if err := a.store.SetZone(in); err != nil {
		return err
	}
	a.audit(r, user, "modification zone", in.Name)
	a.alerts.Check()
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *API) removeZone(w http.ResponseWriter, r *http.Request, user string) error {
	id, err := zoneID(r)
	if err != nil {
		return err
	}
	if err := a.store.RemoveZone(id); err != nil {
		return err
	}
	a.audit(r, user, "suppression zone", id)
	a.alerts.Check()
	w.WriteHeader(http.StatusNoContent)
	return nil
}
