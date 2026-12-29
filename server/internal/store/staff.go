package store

import (
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// keepHolders est la durée pendant laquelle on sait encore qui avait une radio, pour l'historique.
const keepHolders = 366 * 24 * time.Hour

// ErrStaffNumber : deux employés ne peuvent pas avoir le même matricule.
const ErrStaffNumber = InvalidError("un employé porte déjà ce matricule")

// Employee est une personne qui utilise une radio. Seul le nom est obligatoire.
type Employee struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Role   string `json:"role"` // fonction
	Phone  string `json:"phone"`
	Number string `json:"number"` // matricule
}

// Place est l'emplacement fixe d'une radio, par exemple chez un client.
type Place struct {
	Name    string `json:"name"`
	Client  string `json:"client"`
	Contact string `json:"contact"`
	POI     int    `json:"poi,omitempty"` // point d'intérêt de la carte, 0 : aucun
}

// Holder note qui a une radio à partir d'un moment. Name vide : plus personne.
type Holder struct {
	Device   string    `json:"device"`
	Employee int       `json:"employee,omitempty"` // 0 : emplacement, personne, ou employé supprimé depuis
	Name     string    `json:"name"`
	At       time.Time `json:"at"`
}

// Employees renvoie une liste à ne pas modifier.
func (s *Store) Employees() []Employee { return s.read().Employees }

func (d *data) employee(id int) int {
	return slices.IndexFunc(d.Employees, func(e Employee) bool { return e.ID == id })
}

// cleanText vérifie un champ facultatif.
func cleanText(text string, limit int) (string, error) {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > limit || strings.ContainsFunc(text, unicode.IsControl) {
		return "", InvalidError("un champ est trop long ou contient un caractère interdit")
	}
	return text, nil
}

func (e *Employee) clean() (err error) {
	if e.Name, err = cleanName(e.Name, 60); err != nil {
		return err
	}
	if e.Role, err = cleanText(e.Role, 40); err != nil {
		return err
	}
	if e.Phone, err = cleanText(e.Phone, 30); err != nil {
		return err
	}
	e.Number, err = cleanText(e.Number, 30)
	return err
}

func (d *data) checkNumber(e Employee) error {
	for _, o := range d.Employees {
		if e.Number != "" && o.ID != e.ID && strings.EqualFold(o.Number, e.Number) {
			return ErrStaffNumber
		}
	}
	return nil
}

func (s *Store) AddEmployee(e Employee) (Employee, error) {
	if err := e.clean(); err != nil {
		return e, err
	}
	err := s.update(func(next *data) error {
		e.ID = 1
		for _, o := range next.Employees {
			e.ID = max(e.ID, o.ID+1)
		}
		next.Employees = append(next.Employees, e)
		return next.checkNumber(e)
	})
	return e, err
}

// SetEmployee change une fiche. Un nouveau nom corrige aussi l'historique de cette personne.
func (s *Store) SetEmployee(e Employee) error {
	if err := e.clean(); err != nil {
		return err
	}
	return s.update(func(next *data) error {
		i := next.employee(e.ID)
		if i < 0 {
			return ErrNotFound
		}
		next.Employees[i] = e
		for j := range next.Holders {
			if next.Holders[j].Employee == e.ID {
				next.Holders[j].Name = e.Name
			}
		}
		return next.checkNumber(e)
	})
}

// RemoveEmployee supprime une fiche et libère sa radio. Son nom reste dans l'historique.
func (s *Store) RemoveEmployee(id int) error {
	return s.update(func(next *data) error {
		i := next.employee(id)
		if i < 0 {
			return ErrNotFound
		}
		next.Employees = slices.Delete(next.Employees, i, i+1)
		for j := range next.Devices {
			if next.Devices[j].Employee == id {
				next.assign(j, 0, nil, time.Now())
			}
		}
		for j := range next.Holders {
			if next.Holders[j].Employee == id {
				next.Holders[j].Employee = 0 // le numéro pourra resservir
			}
		}
		return nil
	})
}

// Assign affecte une radio à un employé, à un emplacement fixe, ou à personne (0 et nil).
// Un employé n'a qu'une radio : celle qu'il avait est libérée.
func (s *Store) Assign(device string, employee int, place *Place) error {
	if employee != 0 && place != nil {
		return InvalidError("choisir un employé ou un emplacement, pas les deux")
	}
	if place != nil {
		p := *place
		var err error
		if p.Name, err = cleanName(p.Name, 60); err != nil {
			return err
		}
		if p.Client, err = cleanText(p.Client, 60); err != nil {
			return err
		}
		if p.Contact, err = cleanText(p.Contact, 60); err != nil {
			return err
		}
		place = &p
	}
	return s.update(func(next *data) error {
		i := next.device(device)
		if i < 0 {
			return ErrNotFound
		}
		if employee != 0 && next.employee(employee) < 0 {
			return InvalidError("cet employé n'existe plus")
		}
		if place != nil && place.POI != 0 && !slices.ContainsFunc(next.POIs, func(p POI) bool { return p.ID == place.POI }) {
			return InvalidError("ce point d'intérêt n'existe plus")
		}
		now := time.Now()
		for j := range next.Devices {
			if employee != 0 && j != i && next.Devices[j].Employee == employee {
				next.assign(j, 0, nil, now)
			}
		}
		next.assign(i, employee, place, now)
		return nil
	})
}

// assign change l'affectation de la radio i et la note, si le porteur change vraiment.
func (d *data) assign(i, employee int, place *Place, now time.Time) {
	v := &d.Devices[i]
	before := d.holder(*v)
	same := v.Employee == employee
	v.Employee, v.Place = employee, place
	if name := d.holder(*v); !same || name != before {
		d.note(v.ID, employee, name, now)
	}
}

func (d *data) note(device string, employee int, name string, now time.Time) {
	d.Holders = append(d.Holders, Holder{device, employee, name, now.UTC()})
	// Une ligne ne sert plus quand la suivante de la même radio est elle-même trop ancienne.
	newer := map[string]time.Time{}
	var kept []Holder
	for _, h := range slices.Backward(d.Holders) {
		if next, ok := newer[h.Device]; !ok || now.Sub(next) < keepHolders {
			kept = append(kept, h)
		}
		newer[h.Device] = h.At
	}
	slices.Reverse(kept)
	d.Holders = kept
}

func (d *data) holder(v Device) string {
	if v.Place != nil {
		return v.Place.Name
	}
	if i := d.employee(v.Employee); v.Employee != 0 && i >= 0 {
		return d.Employees[i].Name
	}
	return ""
}

// HolderAt donne le nom de la personne ou du lieu qui avait une radio à ce moment, vide si on ne le sait pas.
func (s *Store) HolderAt(device string, at time.Time) string {
	for _, h := range slices.Backward(s.read().Holders) {
		if h.Device == device && !h.At.After(at) {
			return h.Name
		}
	}
	return ""
}
