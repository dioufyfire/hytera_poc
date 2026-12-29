package store

import "slices"

// POI est un point d'intérêt placé sur la carte : bureau, dépôt, hôpital, point de rendez-vous…
type POI struct {
	ID   int     `json:"id"`
	Name string  `json:"name"`
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
}

func (s *Store) POIs() []POI { return s.read().POIs }

func (d *data) checkPOI(p *POI) error {
	name, err := cleanName(p.Name, 40)
	if err != nil {
		return err
	}
	p.Name = name
	if p.Lat < -90 || p.Lat > 90 || p.Lon < -180 || p.Lon > 180 {
		return InvalidError("point hors de la carte")
	}
	return nil
}

func (s *Store) AddPOI(p POI) (POI, error) {
	err := s.update(func(next *data) error {
		p.ID = 1
		for _, o := range next.POIs {
			p.ID = max(p.ID, o.ID+1)
		}
		if err := next.checkPOI(&p); err != nil {
			return err
		}
		next.POIs = append(next.POIs, p)
		return nil
	})
	return p, err
}

func (s *Store) SetPOI(p POI) error {
	return s.update(func(next *data) error {
		i := slices.IndexFunc(next.POIs, func(o POI) bool { return o.ID == p.ID })
		if i < 0 {
			return ErrNotFound
		}
		if err := next.checkPOI(&p); err != nil {
			return err
		}
		next.POIs[i] = p
		return nil
	})
}

func (s *Store) RemovePOI(id int) error {
	return s.update(func(next *data) error {
		i := slices.IndexFunc(next.POIs, func(o POI) bool { return o.ID == id })
		if i < 0 {
			return ErrNotFound
		}
		next.POIs = slices.Delete(next.POIs, i, i+1)
		for j := range next.Devices { // le numéro pourra resservir
			if v := &next.Devices[j]; v.Place != nil && v.Place.POI == id {
				place := *v.Place
				place.POI = 0
				v.Place = &place
			}
		}
		return nil
	})
}
