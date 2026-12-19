package admin

import (
	"errors"
	"net/http"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/audit"
	"github.com/dioufyfire/hytera_poc/server/internal/store"
)

const auditPage = 500

type auditPageReply struct {
	Entries []audit.Entry `json:"entries"` // du plus récent au plus ancien
	More    bool          `json:"more"`    // d'autres lignes plus anciennes : réduire la période
}

// listAudit donne le journal des accès entre from et to (RFC 3339), filtré par compte et par texte.
func (a *API) listAudit(w http.ResponseWriter, r *http.Request, user string) error {
	q := r.URL.Query()
	from, err1 := time.Parse(time.RFC3339, q.Get("from"))
	to, err2 := time.Parse(time.RFC3339, q.Get("to"))
	if err1 != nil || err2 != nil {
		return store.InvalidError("dates illisibles")
	}
	list, more, err := a.access.List(audit.Filter{From: from, To: to, User: q.Get("user"), Text: q.Get("q"), Limit: auditPage})
	if errors.Is(err, audit.ErrSpan) {
		return store.InvalidError("choisir une période de 12 mois au plus")
	}
	if err != nil {
		return err
	}
	a.audit(r, user, "consultation journal des accès", from.Format(time.DateOnly)+" "+to.Format(time.DateOnly))
	reply(w, http.StatusOK, auditPageReply{list, more})
	return nil
}
