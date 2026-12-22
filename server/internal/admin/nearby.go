package admin

import (
	"fmt"
	"net/http"

	"github.com/dioufyfire/hytera_poc/server/internal/nearby"
	"github.com/dioufyfire/hytera_poc/server/internal/store"
)

// nearbyReply ne contient pas les clés, seulement si elles sont enregistrées.
type nearbyReply struct {
	Enabled bool          `json:"enabled"`
	HasKey  bool          `json:"has_key"`
	HasMap  bool          `json:"has_map_key"`
	Monthly int           `json:"monthly"`
	Reserve int           `json:"reserve"`
	Status  nearby.Status `json:"status"`
}

func (a *API) showNearby(w http.ResponseWriter, _ *http.Request, _ string) error {
	n := a.store.Nearby()
	reply(w, http.StatusOK, nearbyReply{n.Enabled, n.Key != "", n.MapKey != "", n.Monthly, n.Reserve, a.nearby.Status()})
	return nil
}

func (a *API) setNearby(w http.ResponseWriter, r *http.Request, user string) error {
	var in store.Nearby
	if err := read(w, r, &in); err != nil {
		return err
	}
	if err := a.store.SetNearby(in); err != nil {
		return err
	}
	a.nearby.Retry() // la nouvelle clé est essayée tout de suite, même si l'ancienne était refusée
	what := "désactivée"
	if in.Enabled {
		what = "activée"
	}
	what = fmt.Sprintf("%s, %d demandes par radio et par mois, %d en réserve pour les SOS", what, in.Monthly, in.Reserve)
	if in.Key != "" || in.MapKey != "" {
		what += ", nouvelle clé"
	}
	a.audit(r, user, "réglage de la localisation sans GPS", what)
	w.WriteHeader(http.StatusNoContent)
	return nil
}
