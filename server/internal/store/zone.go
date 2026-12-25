package store

import (
	"fmt"
	"math"
	"slices"
)

// Types de zone.
const (
	Forbidden = "forbidden" // alerte quand une radio y entre
	Site      = "site"      // alerte quand une radio en sort
)

const maxZonePoints = 50

// Zone est un polygone dessiné dans la console, en degrés : [latitude, longitude] pour chaque coin.
type Zone struct {
	ID     int          `json:"id"`
	Name   string       `json:"name"`
	Kind   string       `json:"kind"`
	Points [][2]float64 `json:"points"`
	All    bool         `json:"all"`    // toutes les radios
	Groups []uint16     `json:"groups"` // sinon, les radios autorisées dans ces groupes
}

func (s *Store) Zones() []Zone { return s.read().Zones }

// Concerns dit si la zone surveille une radio.
func (z Zone) Concerns(d Device) bool {
	if z.All {
		return true
	}
	for _, g := range d.Groups {
		if slices.Contains(z.Groups, g) {
			return true
		}
	}
	return false
}

// Contains dit si un point est dans le polygone (méthode du rayon : on compte les côtés traversés).
func (z Zone) Contains(lat, lon float64) bool {
	in := false
	for i, j := 0, len(z.Points)-1; i < len(z.Points); j, i = i, i+1 {
		a, b := z.Points[i], z.Points[j]
		if (a[0] > lat) != (b[0] > lat) && lon < (b[1]-a[1])*(lat-a[0])/(b[0]-a[0])+a[1] {
			in = !in
		}
	}
	return in
}

// Edge est la distance en mètres d'un point à la limite de la zone, qu'il soit dedans ou dehors.
func (z Zone) Edge(lat, lon float64) float64 {
	const degree = 6371e3 * math.Pi / 180       // mètres par degré de latitude
	flat := func(p [2]float64) (x, y float64) { // le point est l'origine ; la Terre est plate à cette échelle
		return (p[1] - lon) * degree * math.Cos(lat*math.Pi/180), (p[0] - lat) * degree
	}
	nearest := math.Inf(1)
	for i, j := 0, len(z.Points)-1; i < len(z.Points); j, i = i, i+1 {
		ax, ay := flat(z.Points[j])
		bx, by := flat(z.Points[i])
		dx, dy := bx-ax, by-ay
		t := 0.0
		if length := dx*dx + dy*dy; length > 0 {
			t = min(1, max(0, -(ax*dx+ay*dy)/length))
		}
		nearest = min(nearest, math.Hypot(ax+t*dx, ay+t*dy))
	}
	return nearest
}

func (d *data) checkZone(z *Zone) error {
	name, err := cleanName(z.Name, 40)
	if err != nil {
		return err
	}
	z.Name = name
	if z.Kind != Forbidden && z.Kind != Site {
		return InvalidError("type de zone inconnu")
	}
	if len(z.Points) < 3 || len(z.Points) > maxZonePoints {
		return InvalidError(fmt.Sprintf("une zone a de 3 à %d coins", maxZonePoints))
	}
	for _, p := range z.Points {
		if p[0] < -90 || p[0] > 90 || p[1] < -180 || p[1] > 180 {
			return InvalidError("coin hors de la carte")
		}
	}
	z.Groups = slices.Clone(z.Groups)
	slices.Sort(z.Groups)
	z.Groups = slices.Compact(z.Groups)
	if z.All {
		z.Groups = nil
	}
	if z.Groups == nil {
		z.Groups = []uint16{}
	}
	for _, g := range z.Groups {
		if d.group(g) < 0 {
			return InvalidError(fmt.Sprintf("groupe %d inconnu", g))
		}
	}
	if !z.All && len(z.Groups) == 0 {
		return InvalidError("choisir les radios concernées")
	}
	for _, o := range d.Zones {
		if o.ID != z.ID && o.Name == z.Name {
			return InvalidError("une zone porte déjà ce nom")
		}
	}
	return nil
}

func (s *Store) AddZone(z Zone) (Zone, error) {
	err := s.update(func(next *data) error {
		z.ID = 1
		for _, o := range next.Zones {
			z.ID = max(z.ID, o.ID+1)
		}
		if err := next.checkZone(&z); err != nil {
			return err
		}
		next.Zones = append(next.Zones, z)
		return nil
	})
	return z, err
}

func (s *Store) SetZone(z Zone) error {
	return s.update(func(next *data) error {
		i := slices.IndexFunc(next.Zones, func(o Zone) bool { return o.ID == z.ID })
		if i < 0 {
			return ErrNotFound
		}
		if err := next.checkZone(&z); err != nil {
			return err
		}
		next.Zones[i] = z
		return nil
	})
}

func (s *Store) RemoveZone(id int) error {
	return s.update(func(next *data) error {
		i := slices.IndexFunc(next.Zones, func(o Zone) bool { return o.ID == id })
		if i < 0 {
			return ErrNotFound
		}
		next.Zones = slices.Delete(next.Zones, i, i+1)
		return nil
	})
}
