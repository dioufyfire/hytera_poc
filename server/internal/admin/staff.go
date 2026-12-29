package admin

import (
	"net/http"

	"github.com/dioufyfire/hytera_poc/server/internal/store"
)

type holderInput struct {
	Employee int          `json:"employee"`
	Place    *store.Place `json:"place"`
}

// assignDevice affecte une radio à un employé, à un emplacement fixe ou à personne. La radio reste connectée.
func (a *API) assignDevice(w http.ResponseWriter, r *http.Request, user string) error {
	var in holderInput
	if err := read(w, r, &in); err != nil {
		return err
	}
	id := r.PathValue("id")
	if err := a.store.Assign(id, in.Employee, in.Place); err != nil {
		return err
	}
	holder := "personne"
	if in.Place != nil {
		holder = in.Place.Name
	}
	for _, e := range a.store.Employees() {
		if e.ID == in.Employee {
			holder = e.Name
		}
	}
	a.audit(r, user, "affectation radio", id+" : "+holder)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *API) addEmployee(w http.ResponseWriter, r *http.Request, user string) error {
	var in store.Employee
	if err := read(w, r, &in); err != nil {
		return err
	}
	e, err := a.store.AddEmployee(in)
	if err != nil {
		return err
	}
	a.audit(r, user, "ajout employé", e.Name)
	reply(w, http.StatusCreated, e)
	return nil
}

func (a *API) setEmployee(w http.ResponseWriter, r *http.Request, user string) error {
	var in store.Employee
	if err := read(w, r, &in); err != nil {
		return err
	}
	id, err := zoneID(r)
	if err != nil {
		return err
	}
	in.ID = id
	if err := a.store.SetEmployee(in); err != nil {
		return err
	}
	a.audit(r, user, "modification employé", in.Name)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *API) removeEmployee(w http.ResponseWriter, r *http.Request, user string) error {
	id, err := zoneID(r)
	if err != nil {
		return err
	}
	name := ""
	for _, e := range a.store.Employees() {
		if e.ID == id {
			name = e.Name
		}
	}
	if err := a.store.RemoveEmployee(id); err != nil {
		return err
	}
	a.audit(r, user, "suppression employé", name)
	w.WriteHeader(http.StatusNoContent)
	return nil
}
