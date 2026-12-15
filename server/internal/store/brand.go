package store

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"regexp"
	"slices"
)

const (
	maxBrandName = 60
	MaxLogo      = 512 << 10
	defaultColor = "#0b6478"
)

var hexColor = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// Brand est l'apparence de la console chez un client : son nom, sa couleur et son logo, repris
// aussi dans les rapports.
type Brand struct {
	Name  string `json:"name"`  // vide : PoC Pro
	Color string `json:"color"` // #rrggbb
}

// logo est gardé à part dans le fichier, pour ne pas copier l'image à chaque lecture des réglages.
type logo struct {
	Type string `json:"type"`
	Data []byte `json:"data"`
}

// Logo est l'image du client et son type, ou rien.
func (s *Store) Logo() (data []byte, contentType string) {
	if l := s.read().Logo; l != nil {
		return l.Data, l.Type
	}
	return nil, ""
}

// LogoVersion change avec le logo, pour que les navigateurs ne gardent pas l'ancien. Vide : pas de logo.
func (s *Store) LogoVersion() string {
	data, _ := s.Logo()
	if data == nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:6])
}

func (s *Store) Brand() Brand {
	if b := s.read().Brand; b != nil {
		return *b
	}
	return Brand{Color: defaultColor}
}

func (s *Store) SetBrand(b Brand) error {
	var err error
	if b.Name != "" {
		if b.Name, err = cleanName(b.Name, maxBrandName); err != nil {
			return err
		}
	}
	if !hexColor.MatchString(b.Color) {
		return InvalidError("couleur invalide, au format #rrggbb")
	}
	return s.update(func(next *data) error {
		next.Brand = &b
		return nil
	})
}

// SetLogo remplace le logo. Seules les images PNG, JPEG et WebP sont acceptées : un SVG peut contenir
// du code, qui s'exécuterait sur la console.
func (s *Store) SetLogo(image []byte) error {
	if len(image) == 0 || len(image) > MaxLogo {
		return InvalidError("le logo doit peser moins de 512 Ko")
	}
	kind := http.DetectContentType(image)
	if !slices.Contains([]string{"image/png", "image/jpeg", "image/webp"}, kind) {
		return InvalidError("le logo doit être une image PNG, JPEG ou WebP")
	}
	l := &logo{kind, slices.Clone(image)}
	return s.update(func(next *data) error {
		next.Logo = l
		return nil
	})
}

func (s *Store) RemoveLogo() error {
	return s.update(func(next *data) error {
		next.Logo = nil
		return nil
	})
}
