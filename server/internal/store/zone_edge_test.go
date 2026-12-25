package store

import (
	"math"
	"testing"
)

func TestZoneEdge(t *testing.T) {
	z := Zone{Points: [][2]float64{{14.70, -17.45}, {14.71, -17.45}, {14.71, -17.44}, {14.70, -17.44}}}
	const degree = 111195.0
	narrow := math.Cos(14.7 * math.Pi / 180)
	for _, c := range []struct{ lat, lon, want float64 }{
		{14.701, -17.445, 0.001 * degree},               // dedans, près du bas
		{14.698, -17.445, 0.002 * degree},               // dehors, en face d'un côté
		{14.705, -17.437, 0.003 * degree * narrow},      // dehors, à l'est
		{14.697, -17.45 - 0.004/narrow, 0.005 * degree}, // dehors, en face d'un coin
		{14.705, -17.45, 0},
	} {
		if got := z.Edge(c.lat, c.lon); math.Abs(got-c.want) > 1 {
			t.Errorf("(%v, %v) : %.1f m au lieu de %.1f", c.lat, c.lon, got, c.want)
		}
	}
}
