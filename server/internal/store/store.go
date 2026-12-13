// Package store garde les groupes et les radios autorisées dans un fichier JSON.
//
// Étape provisoire : PostgreSQL le remplacera avec la console d'administration.
package store

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

type Group struct {
	ID   uint16 `json:"id"`
	Name string `json:"name"`
}

type Device struct {
	ID        string   `json:"id"`         // numéro de série
	Label     string   `json:"label"`      // nom affiché
	TokenHash string   `json:"token_hash"` // SHA-256 du jeton : le jeton lui-même n'est pas gardé
	Priority  int      `json:"priority"`   // plus grand = plus prioritaire
	Groups    []uint16 `json:"groups"`
	Disabled  bool     `json:"disabled,omitempty"`
}

type Store struct {
	Groups  []Group  `json:"groups"`
	Devices []Device `json:"devices"`

	path string
}

func Load(path string) (*Store, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	s := &Store{path: path}
	if err := json.Unmarshal(data, s); err != nil {
		return nil, fmt.Errorf("%s : %w", path, err)
	}
	return s, s.check()
}

// Create prépare un fichier neuf avec un premier groupe. Échoue si le fichier existe.
func Create(path, group string) error {
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s existe déjà", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	s := &Store{Groups: []Group{{ID: 1, Name: group}}, Devices: []Device{}, path: path}
	return s.save()
}

func (s *Store) check() error {
	ids := map[uint16]bool{}
	for _, g := range s.Groups {
		if g.ID == 0 || ids[g.ID] {
			return fmt.Errorf("groupe %d : identifiant nul ou en double", g.ID)
		}
		ids[g.ID] = true
	}
	seen := map[string]bool{}
	for _, d := range s.Devices {
		if d.ID == "" || seen[d.ID] {
			return fmt.Errorf("radio %q : identifiant vide ou en double", d.ID)
		}
		seen[d.ID] = true
		for _, g := range d.Groups {
			if !ids[g] {
				return fmt.Errorf("radio %q : groupe %d inconnu", d.ID, g)
			}
		}
	}
	return nil
}

// Enroll ajoute une radio, ou renouvelle son jeton si elle existe. Le jeton n'est montré qu'ici.
func (s *Store) Enroll(d Device) (token string, err error) {
	token = rand.Text()
	d.TokenHash = hash(token)
	devices := slices.Clone(s.Devices)
	if i := slices.IndexFunc(devices, func(o Device) bool { return o.ID == d.ID }); i >= 0 {
		devices[i] = d
	} else {
		devices = append(devices, d)
	}
	next := &Store{Groups: s.Groups, Devices: devices, path: s.path}
	if err := next.check(); err != nil {
		return "", err
	}
	if err := next.save(); err != nil {
		return "", err
	}
	s.Devices = devices
	return token, nil
}

// Authenticate renvoie la radio si elle est connue, active et présente le bon jeton.
func (s *Store) Authenticate(id, token string) (Device, bool) {
	given := hash(token)
	for _, d := range s.Devices {
		if d.ID == id {
			good := subtle.ConstantTimeCompare([]byte(given), []byte(d.TokenHash)) == 1
			return d, good && !d.Disabled
		}
	}
	return Device{}, false
}

func (s *Store) GroupsOf(d Device) []Group {
	var out []Group
	for _, g := range s.Groups {
		if slices.Contains(d.Groups, g.ID) {
			out = append(out, g)
		}
	}
	return out
}

// save écrit à côté puis renomme : le fichier n'est jamais à moitié écrit.
func (s *Store) save() error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".ptt-*") // droits 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.path)
}

func hash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
