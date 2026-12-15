package admin

import (
	"net/http"
	"slices"
	"strconv"

	"github.com/dioufyfire/hytera_poc/server/internal/proto"
	"github.com/dioufyfire/hytera_poc/server/internal/store"
)

// Voice relie un navigateur à un groupe ou à une radio, voir server.Console.
type Voice func(w http.ResponseWriter, r *http.Request, user string, group uint16, device string, valid func() bool)

func (a *API) openVoice(w http.ResponseWriter, r *http.Request, user string) error {
	valid := func() bool {
		_, ok := a.user(r)
		return ok
	}
	if device := r.URL.Query().Get("call"); device != "" {
		if _, ok := a.store.Settings(device); !ok {
			return store.ErrNotFound
		}
		a.voice(w, r, user, 0, device, valid)
		return nil
	}
	if r.URL.Query().Get("all") == "1" { // annonce générale
		a.voice(w, r, user, 0, "", valid)
		return nil
	}
	id, err := strconv.ParseUint(r.URL.Query().Get("group"), 10, 16)
	if err != nil || !slices.ContainsFunc(a.store.Groups(), func(g store.Group) bool { return g.ID == uint16(id) }) {
		return store.ErrNotFound
	}
	a.voice(w, r, user, uint16(id), "", valid)
	return nil
}

func (a *API) setConsole(w http.ResponseWriter, r *http.Request, user string) error {
	var in store.Console
	if err := read(w, r, &in); err != nil {
		return err
	}
	before := a.store.Console().Texts
	if err := a.store.SetConsole(in); err != nil {
		return err
	}
	a.audit(user, "réglage de la console", in.Label)
	if !slices.Equal(before, a.store.Console().Texts) { // reçues à la connexion
		for _, d := range a.store.Devices() {
			a.hub.Kick(d.ID, proto.ErrUpdated)
		}
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
