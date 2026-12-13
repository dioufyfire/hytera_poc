package store

import "fmt"

const maxDays = 365

// Recording règle l'historique des appels. Sans enregistrement, l'historique garde seulement qui a parlé et quand.
type Recording struct {
	Days    int  `json:"days"`    // durée de conservation
	Groups  bool `json:"groups"`  // enregistrer la voix des groupes
	Private bool `json:"private"` // enregistrer la voix des appels privés
}

func (s *Store) Recording() Recording {
	if r := s.read().Recording; r != nil {
		return *r
	}
	return Recording{Days: 90, Groups: true}
}

func (s *Store) SetRecording(r Recording) error {
	if r.Days < 1 || r.Days > maxDays {
		return InvalidError(fmt.Sprintf("la durée va de 1 à %d jours", maxDays))
	}
	return s.update(func(next *data) error {
		next.Recording = &r
		return nil
	})
}
