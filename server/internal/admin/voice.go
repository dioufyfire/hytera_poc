package admin

import (
	"net/http"
	"slices"
	"strconv"

	"github.com/dioufyfire/hytera_poc/server/internal/store"
)

// Voice relie un navigateur à un groupe, voir server.Console.
type Voice func(w http.ResponseWriter, r *http.Request, user string, group uint16, valid func() bool)

func (a *API) openVoice(w http.ResponseWriter, r *http.Request, user string) error {
	id, err := strconv.ParseUint(r.URL.Query().Get("group"), 10, 16)
	if err != nil || !slices.ContainsFunc(a.store.Groups(), func(g store.Group) bool { return g.ID == uint16(id) }) {
		return store.ErrNotFound
	}
	a.voice(w, r, user, uint16(id), func() bool {
		_, ok := a.sessions.user(r)
		return ok
	})
	return nil
}

func (a *API) setConsole(w http.ResponseWriter, r *http.Request, user string) error {
	var in store.Console
	if err := read(w, r, &in); err != nil {
		return err
	}
	if err := a.store.SetConsole(in); err != nil {
		return err
	}
	a.audit(user, "réglage voix de la console", in.Label)
	w.WriteHeader(http.StatusNoContent)
	return nil
}
