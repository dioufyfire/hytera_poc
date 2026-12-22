package nearby

import (
	"math"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/position"
	"github.com/dioufyfire/hytera_poc/server/internal/proto"
)

const (
	learnAccuracy = 30.0                 // mètres : une position GPS moins précise n'apprend rien
	movedMeters   = 300.0                // vu plus loin que cela : le point d'accès s'est déplacé
	agreeMeters   = 150.0                // écart admis entre les points d'accès d'un même relevé
	minAccuracy   = 50.0                 // un Wi-Fi porte à quelques dizaines de mètres
	forgetAfter   = 180 * 24 * time.Hour // point d'accès jamais revu
	maxPlaces     = 100_000
)

// place est un point d'accès Wi-Fi, situé par le GPS des radios qui l'ont capté.
type place struct {
	Lat   float64 `json:"la"`
	Lon   float64 `json:"lo"`
	N     int     `json:"n"`           // relevés
	Moves int     `json:"m,omitempty"` // déplacements constatés : partage de connexion, véhicule
	Seen  int64   `json:"t"`           // secondes depuis 1970
}

func learn(places map[string]place, wifi []proto.Wifi, p proto.Position, now time.Time) {
	for _, w := range wifi {
		old, ok := places[w.MAC]
		switch {
		case !ok && len(places) >= maxPlaces:
			continue
		case !ok:
			old = place{Lat: p.Lat, Lon: p.Lon, N: 1}
		case position.Meters(old.Lat, old.Lon, p.Lat, p.Lon) > movedMeters:
			old = place{Lat: p.Lat, Lon: p.Lon, N: 1, Moves: old.Moves + 1}
		default: // moyenne, où chaque relevé compte encore au moins pour un vingtième
			n := float64(min(old.N, 19))
			old.Lat = (old.Lat*n + p.Lat) / (n + 1)
			old.Lon = (old.Lon*n + p.Lon) / (n + 1)
			old.N++
		}
		old.Seen = now.Unix()
		places[w.MAC] = old
	}
}

// find situe un relevé d'après les points d'accès déjà connus. Il en faut deux qui concordent : un seul
// a pu être déplacé.
func find(places map[string]place, wifi []proto.Wifi) (Fix, bool) {
	var known []place
	var weights []float64
	for _, w := range wifi {
		if p, ok := places[w.MAC]; ok && p.Moves < 2 {
			known = append(known, p)
			weights = append(weights, math.Pow(10, float64(w.DBm)/20)) // plus fort : plus proche
		}
	}
	if len(known) < 2 {
		return Fix{}, false
	}
	var lat, lon, sum float64
	for i, p := range known {
		lat, lon, sum = lat+p.Lat*weights[i], lon+p.Lon*weights[i], sum+weights[i]
	}
	fix := Fix{Lat: lat / sum, Lon: lon / sum}
	spread := 0.0
	for _, p := range known {
		spread = max(spread, position.Meters(fix.Lat, fix.Lon, p.Lat, p.Lon))
	}
	if spread > agreeMeters {
		return Fix{}, false
	}
	fix.Accuracy = minAccuracy + spread
	return fix, true
}
