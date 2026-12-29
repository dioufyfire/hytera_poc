package admin

import (
	"bytes"
	"errors"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/history"
	"github.com/dioufyfire/hytera_poc/server/internal/store"
)

const historyPage = 50

// historyEntry ajoute l'employé ou le lieu à qui chaque radio était affectée à ce moment-là.
type historyEntry struct {
	history.Entry
	FromHolder string `json:"from_holder,omitempty"`
	ToHolder   string `json:"to_holder,omitempty"`
}

func (a *API) listHistory(w http.ResponseWriter, r *http.Request, _ string) error {
	q := r.URL.Query()
	f := history.Filter{Device: q.Get("device"), Limit: historyPage}
	var err error
	if v := q.Get("before"); v != "" {
		if f.Before, err = strconv.ParseInt(v, 10, 64); err != nil {
			return store.InvalidError("date illisible")
		}
	}
	if v := q.Get("group"); v != "" {
		group, err := strconv.ParseUint(v, 10, 16)
		if err != nil {
			return store.InvalidError("groupe illisible")
		}
		f.Group = uint16(group)
	}
	list, err := a.history.List(f)
	if err != nil {
		return err
	}
	out := make([]historyEntry, len(list))
	for i, e := range list {
		at := time.UnixMilli(e.ID)
		out[i] = historyEntry{Entry: e, FromHolder: a.store.HolderAt(e.From.Device, at)}
		if e.To != nil {
			out[i].ToHolder = a.store.HolderAt(e.To.Device, at)
		}
	}
	reply(w, http.StatusOK, out)
	return nil
}

func (a *API) playHistory(w http.ResponseWriter, r *http.Request, user string) error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return store.ErrNotFound
	}
	sound, err := a.history.Audio(id)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return store.ErrNotFound
	case errors.Is(err, history.ErrUnreadable):
		a.log.Error("écoute impossible", "id", id, "err", err)
		return store.InvalidError(err.Error())
	case err != nil:
		return err
	}
	if part := r.Header.Get("Range"); part == "" || part == "bytes=0-" { // une fois par écoute
		a.audit(r, user, "écoute enregistrement", time.UnixMilli(id).UTC().Format("2006-01-02 15:04:05")+" UTC (n° "+strconv.FormatInt(id, 10)+")")
	}
	w.Header().Set("Content-Type", "audio/ogg")
	w.Header().Set("Cache-Control", "private, no-store")
	http.ServeContent(w, r, "", time.UnixMilli(id), bytes.NewReader(sound))
	return nil
}

func (a *API) setRecording(w http.ResponseWriter, r *http.Request, user string) error {
	var in store.Recording
	if err := read(w, r, &in); err != nil {
		return err
	}
	if err := a.store.SetRecording(in); err != nil {
		return err
	}
	a.audit(r, user, "réglage enregistrement", in)
	a.history.Purge()
	a.tracks.Purge()
	a.messages.Purge()
	w.WriteHeader(http.StatusNoContent)
	return nil
}
