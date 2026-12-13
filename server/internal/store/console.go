package store

import "fmt"

// Console règle la voix des administrateurs dans les groupes.
type Console struct {
	Label    string `json:"label"`    // nom affiché sur les radios
	Priority int    `json:"priority"` // priorité de parole
}

var defaultConsole = Console{Label: "Console", Priority: MaxPriority}

func (s *Store) Console() Console {
	if c := s.read().Console; c != nil {
		return *c
	}
	return defaultConsole
}

func (s *Store) SetConsole(c Console) error {
	if c.Priority < 0 || c.Priority > MaxPriority {
		return InvalidError(fmt.Sprintf("la priorité va de 0 à %d", MaxPriority))
	}
	var err error
	if c.Label, err = cleanName(c.Label, maxDeviceLabel); err != nil {
		return err
	}
	return s.update(func(next *data) error {
		next.Console = &c
		return nil
	})
}
