package admin

import (
	"net/http"

	"github.com/dioufyfire/hytera_poc/server/internal/store"
)

func (a *API) addPOI(w http.ResponseWriter, r *http.Request, user string) error {
	var in store.POI
	if err := read(w, r, &in); err != nil {
		return err
	}
	p, err := a.store.AddPOI(in)
	if err != nil {
		return err
	}
	a.audit(r, user, "ajout point d'intérêt", p.Name)
	reply(w, http.StatusCreated, p)
	return nil
}

func (a *API) setPOI(w http.ResponseWriter, r *http.Request, user string) error {
	var in store.POI
	if err := read(w, r, &in); err != nil {
		return err
	}
	id, err := zoneID(r)
	if err != nil {
		return err
	}
	in.ID = id
	if err := a.store.SetPOI(in); err != nil {
		return err
	}
	a.audit(r, user, "modification point d'intérêt", in.Name)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *API) removePOI(w http.ResponseWriter, r *http.Request, user string) error {
	id, err := zoneID(r)
	if err != nil {
		return err
	}
	if err := a.store.RemovePOI(id); err != nil {
		return err
	}
	a.audit(r, user, "suppression point d'intérêt", id)
	w.WriteHeader(http.StatusNoContent)
	return nil
}
