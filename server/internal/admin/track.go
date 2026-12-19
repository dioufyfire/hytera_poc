package admin

import (
	"net/http"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/store"
	"github.com/dioufyfire/hytera_poc/server/internal/trail"
)

// showTrack renvoie le trajet d'une radio entre from et to, au format RFC 3339.
func (a *API) showTrack(w http.ResponseWriter, r *http.Request, user string) error {
	id := r.PathValue("id")
	if _, ok := a.store.Settings(id); !ok {
		return store.ErrNotFound
	}
	q := r.URL.Query()
	from, err1 := time.Parse(time.RFC3339, q.Get("from"))
	to, err2 := time.Parse(time.RFC3339, q.Get("to"))
	if err1 != nil || err2 != nil {
		return store.InvalidError("dates illisibles")
	}
	points, err := a.tracks.Points(id, from, to)
	if err == trail.ErrSpan {
		return store.InvalidError("choisir une période de 7 jours au plus")
	}
	if err != nil {
		return err
	}
	a.audit(r, user, "consultation trajet", id+" du "+from.UTC().Format("2006-01-02 15:04")+" au "+to.UTC().Format("2006-01-02 15:04")+" UTC")
	if points == nil {
		points = []trail.Point{}
	}
	reply(w, http.StatusOK, points)
	return nil
}
