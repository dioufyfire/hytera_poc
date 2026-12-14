package admin

import (
	"net/http"
	"strconv"

	"github.com/dioufyfire/hytera_poc/server/internal/store"
)

const maxStatsDays = 366

func (a *API) showStats(w http.ResponseWriter, r *http.Request, _ string) error {
	days, err := strconv.Atoi(r.URL.Query().Get("days"))
	if err != nil || days < 1 || days > maxStatsDays {
		return store.InvalidError("durée invalide")
	}
	group := uint64(0)
	if v := r.URL.Query().Get("group"); v != "" {
		if group, err = strconv.ParseUint(v, 10, 16); err != nil {
			return store.InvalidError("groupe illisible")
		}
	}
	reply(w, http.StatusOK, a.stats.Report(days, uint16(group)))
	return nil
}
