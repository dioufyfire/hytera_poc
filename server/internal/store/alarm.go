package store

import (
	"slices"
	"time"
)

// maxAlarms limite l'historique. Les alertes en cours ne sont jamais effacées.
const maxAlarms = 500

// Alarm est une alerte SOS. Elle reste en cours tant que personne ne l'a prise en charge.
type Alarm struct {
	ID       uint32    `json:"id"`
	Key      string    `json:"key"` // choisie par la radio : la même alerte renvoyée n'en crée pas deux
	Device   string    `json:"device"`
	Label    string    `json:"label"`
	Group    uint16    `json:"group"`            // groupe prévenu, 0 : aucun
	Reason   string    `json:"reason,omitempty"` // lone_worker : le travailleur isolé n'a pas répondu
	RaisedAt time.Time `json:"raised_at"`
	AckedBy  string    `json:"acked_by,omitempty"`
	AckedAt  time.Time `json:"acked_at,omitzero"`
}

func (a Alarm) Active() bool { return a.AckedAt.IsZero() }

// Alarms renvoie l'historique, de la plus ancienne à la plus récente. Ne pas modifier.
func (s *Store) Alarms() []Alarm { return s.read().Alarms }

// RaiseAlarm enregistre une alerte. Si la radio en a déjà une en cours, ou renvoie une alerte connue,
// celle-ci est renvoyée et created est faux.
func (s *Store) RaiseAlarm(a Alarm) (out Alarm, created bool, err error) {
	for _, old := range s.Alarms() {
		if old.Device == a.Device && old.Key == a.Key {
			return old, false, nil
		}
	}
	err = s.update(func(next *data) error {
		for i, old := range next.Alarms {
			if old.Device == a.Device && old.Active() { // nouvelle clé : l'app a été réinstallée
				next.Alarms[i].Key = a.Key
				out, created = next.Alarms[i], false
				return nil
			}
		}
		a.ID = 1
		if n := len(next.Alarms); n > 0 {
			a.ID = next.Alarms[n-1].ID + 1
		}
		next.Alarms = append(next.Alarms, a)
		for i := 0; len(next.Alarms) > maxAlarms && i < len(next.Alarms); {
			if next.Alarms[i].Active() {
				i++
			} else {
				next.Alarms = slices.Delete(next.Alarms, i, i+1)
			}
		}
		out, created = a, true
		return nil
	})
	return out, created && err == nil, err
}

// AckAlarm note qui a pris une alerte en charge. changed est faux si c'était déjà fait.
func (s *Store) AckAlarm(id uint32, by string, at time.Time) (out Alarm, changed bool, err error) {
	err = s.update(func(next *data) error {
		i := slices.IndexFunc(next.Alarms, func(a Alarm) bool { return a.ID == id })
		if i < 0 {
			return ErrNotFound
		}
		if next.Alarms[i].Active() {
			next.Alarms[i].AckedBy, next.Alarms[i].AckedAt = by, at
			changed = true
		}
		out = next.Alarms[i]
		return nil
	})
	return out, changed && err == nil, err
}
