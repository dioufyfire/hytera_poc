package store

import (
	"fmt"
	"strings"
	"unicode"
)

const maxNearbyCalls = 10_000

// Nearby règle la localisation sans GPS : quand le GPS d'une radio échoue, les Wi-Fi et antennes qu'elle
// capte sont envoyés à Google, qui en déduit une position. Google exige de montrer ces positions sur sa
// propre carte : la console en change donc aussi.
type Nearby struct {
	Enabled bool   `json:"enabled"`
	Key     string `json:"key"`     // clé de l'API Geolocation, utilisée par le serveur ; jamais renvoyée à la console
	MapKey  string `json:"map_key"` // clé de l'API Map Tiles, utilisée par les navigateurs
	Monthly int    `json:"monthly"` // demandes payantes par radio et par mois
	Reserve int    `json:"reserve"` // demandes en plus, seulement pendant un SOS
}

var defaultNearby = Nearby{Monthly: 200, Reserve: 30}

func (s *Store) Nearby() Nearby {
	if n := s.read().Nearby; n != nil {
		return *n
	}
	return defaultNearby
}

// SetNearby change les réglages. Une clé vide garde la précédente.
//
// Les deux clés sont séparées pour que chacune soit limitée chez Google : celle du serveur à son adresse IP,
// celle de la carte, visible dans le navigateur, au site de la console.
func (s *Store) SetNearby(n Nearby) error {
	n.Key, n.MapKey = strings.TrimSpace(n.Key), strings.TrimSpace(n.MapKey)
	for _, key := range []string{n.Key, n.MapKey} {
		if len(key) > 200 || strings.ContainsFunc(key, func(r rune) bool { return r > unicode.MaxASCII || !unicode.IsGraphic(r) || r == ' ' }) {
			return InvalidError("clé Google invalide")
		}
	}
	if n.Monthly < 0 || n.Monthly > maxNearbyCalls || n.Reserve < 0 || n.Reserve > maxNearbyCalls {
		return InvalidError(fmt.Sprintf("les plafonds vont de 0 à %d demandes", maxNearbyCalls))
	}
	return s.update(func(next *data) error {
		if n.Key == "" && next.Nearby != nil {
			n.Key = next.Nearby.Key
		}
		if n.MapKey == "" && next.Nearby != nil {
			n.MapKey = next.Nearby.MapKey
		}
		if n.Enabled && (n.Key == "" || n.MapKey == "") {
			return InvalidError("donner les deux clés Google pour activer la localisation sans GPS")
		}
		next.Nearby = &n
		return nil
	})
}
