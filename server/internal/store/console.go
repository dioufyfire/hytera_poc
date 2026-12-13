package store

import (
	"fmt"
	"slices"
)

const (
	maxTexts = 10
	maxText  = 40
)

// Console règle la console dans les groupes, et les messages que les radios peuvent envoyer.
type Console struct {
	Label    string   `json:"label"`    // nom affiché sur les radios
	Priority int      `json:"priority"` // priorité de parole
	Texts    []string `json:"texts"`    // réponses rapides des radios, qui n'ont pas de clavier ; nil : par défaut
}

var defaultTexts = []string{"Bien reçu", "Oui", "Non", "J'arrive", "Rappelez-moi"}

func (s *Store) Console() Console {
	out := Console{Label: "Console", Priority: MaxPriority}
	if c := s.read().Console; c != nil {
		out = *c
	}
	if out.Texts == nil {
		out.Texts = defaultTexts
	}
	return out
}

func (s *Store) SetConsole(c Console) error {
	if c.Priority < 0 || c.Priority > MaxPriority {
		return InvalidError(fmt.Sprintf("la priorité va de 0 à %d", MaxPriority))
	}
	var err error
	if c.Label, err = cleanName(c.Label, maxDeviceLabel); err != nil {
		return err
	}
	if len(c.Texts) > maxTexts {
		return InvalidError(fmt.Sprintf("%d réponses rapides au plus", maxTexts))
	}
	c.Texts = slices.Clone(c.Texts)
	for i := range c.Texts {
		if c.Texts[i], err = cleanName(c.Texts[i], maxText); err != nil {
			return InvalidError(fmt.Sprintf("réponse rapide vide, trop longue (%d caractères au plus) ou illisible", maxText))
		}
	}
	return s.update(func(next *data) error {
		next.Console = &c
		return nil
	})
}
