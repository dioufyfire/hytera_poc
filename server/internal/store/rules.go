package store

import (
	"fmt"
	"time"
)

// Rules règle les alertes automatiques de la console. Un seuil à 0 coupe l'alerte.
type Rules struct {
	Battery int `json:"battery"` // pourcentage en dessous duquel la batterie est faible, hors charge
	Offline int `json:"offline"` // minutes sans connexion pour une radio vue en ligne
	Stop    int `json:"stop"`    // minutes sans bouger de plus de 100 m
	Speed   int `json:"speed"`   // km/h

	// Heures de service, au format 07:30, à l'heure du serveur. Vides : toujours. Fin avant début : de nuit.
	Start string `json:"start"`
	End   string `json:"end"`

	// Localisation coupée en dehors des heures de service (sauf SOS). Sans heures de service, sans effet.
	LocateOnDuty bool `json:"locate_on_duty,omitempty"`
}

var defaultRules = Rules{Battery: 15, Offline: 15}

func (s *Store) Rules() Rules {
	if r := s.read().Rules; r != nil {
		return *r
	}
	return defaultRules
}

func (s *Store) SetRules(r Rules) error {
	for _, c := range []struct {
		value, max int
		name       string
	}{{r.Battery, 99, "batterie"}, {r.Offline, 24 * 60, "hors ligne"}, {r.Stop, 24 * 60, "arrêt"}, {r.Speed, 300, "vitesse"}} {
		if c.value < 0 || c.value > c.max {
			return InvalidError(fmt.Sprintf("%s : de 0 à %d", c.name, c.max))
		}
	}
	if (r.Start == "") != (r.End == "") {
		return InvalidError("heures de service : donner le début et la fin, ou aucun des deux")
	}
	for _, h := range []string{r.Start, r.End} {
		if _, err := time.Parse("15:04", h); h != "" && (err != nil || len(h) != 5) {
			return InvalidError("heure invalide : " + h)
		}
	}
	return s.update(func(next *data) error {
		next.Rules = &r
		return nil
	})
}

// OnDuty dit si l'heure est dans le service : les alertes valent, et la localisation peut être limitée à ces heures.
func (r Rules) OnDuty(now time.Time) bool {
	if r.Start == "" {
		return true
	}
	start, _ := time.Parse("15:04", r.Start)
	end, _ := time.Parse("15:04", r.End)
	minute := func(t time.Time) int { return t.Hour()*60 + t.Minute() }
	m, a, b := minute(now), minute(start), minute(end)
	if a <= b {
		return m >= a && m < b
	}
	return m >= a || m < b // service de nuit
}
