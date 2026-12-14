package admin

import (
	"net/http"
	"strconv"

	"github.com/dioufyfire/hytera_poc/server/internal/store"
)

const logsPage = 2000

// listLogs donne les dernières lignes du journal, ou seulement celles qui suivent la ligne after.
func (a *API) listLogs(w http.ResponseWriter, r *http.Request, _ string) error {
	after := int64(0)
	if v := r.URL.Query().Get("after"); v != "" {
		var err error
		if after, err = strconv.ParseInt(v, 10, 64); err != nil || after < 0 {
			return store.InvalidError("numéro de ligne illisible")
		}
	}
	reply(w, http.StatusOK, a.journal.After(after, logsPage))
	return nil
}
