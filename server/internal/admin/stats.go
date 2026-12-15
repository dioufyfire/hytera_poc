package admin

import (
	"net/http"
	"strconv"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/store"
)

const maxStatsDays = 366

// showStats compte les derniers jours (days), ou les jours de from à to compris (AAAA-MM-JJ).
func (a *API) showStats(w http.ResponseWriter, r *http.Request, _ string) error {
	q := r.URL.Query()
	group := uint64(0)
	if v := q.Get("group"); v != "" {
		var err error
		if group, err = strconv.ParseUint(v, 10, 16); err != nil {
			return store.InvalidError("groupe illisible")
		}
	}
	if q.Has("from") {
		first, err1 := time.Parse(time.DateOnly, q.Get("from"))
		last, err2 := time.Parse(time.DateOnly, q.Get("to"))
		if err1 != nil || err2 != nil || last.Before(first) || last.Sub(first) >= maxStatsDays*24*time.Hour {
			return store.InvalidError("période invalide")
		}
		reply(w, http.StatusOK, a.stats.Between(first, last, uint16(group)))
		return nil
	}
	days, err := strconv.Atoi(q.Get("days"))
	if err != nil || days < 1 || days > maxStatsDays {
		return store.InvalidError("durée invalide")
	}
	reply(w, http.StatusOK, a.stats.Report(days, uint16(group)))
	return nil
}
