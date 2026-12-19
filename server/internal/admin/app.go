package admin

import (
	"io"
	"net/http"
	"strings"

	"github.com/dioufyfire/hytera_poc/server/internal/store"
	"github.com/dioufyfire/hytera_poc/server/internal/update"
)

type appReply struct {
	Release *update.Release `json:"release"` // null : aucune version publiée
	Radios  []update.Radio  `json:"radios"`
}

func (a *API) showApp(w http.ResponseWriter, _ *http.Request, _ string) error {
	rel, radios := a.updates.Status()
	reply(w, http.StatusOK, appReply{rel, radios})
	return nil
}

// publishApp reçoit l'APK tel quel. ?devices=A,B limite la publication à ces radios.
func (a *API) publishApp(w http.ResponseWriter, r *http.Request, user string) error {
	apk, err := io.ReadAll(http.MaxBytesReader(w, r.Body, update.MaxAPK))
	if err != nil {
		return store.InvalidError("fichier trop gros ou incomplet")
	}
	var devices []string
	if v := r.URL.Query().Get("devices"); v != "" {
		devices = strings.Split(v, ",")
		for _, d := range devices {
			if _, ok := a.store.Settings(d); !ok {
				return store.InvalidError("radio inconnue ou désactivée : " + d)
			}
		}
	}
	rel, err := a.updates.Publish(apk, devices, user)
	if err != nil {
		return err
	}
	a.audit(r, user, "publication application", rel.Name)
	a.showApp(w, r, user)
	return nil
}

func (a *API) withdrawApp(w http.ResponseWriter, r *http.Request, user string) error {
	if err := a.updates.Withdraw(); err != nil {
		return err
	}
	a.audit(r, user, "retrait application", "")
	w.WriteHeader(http.StatusNoContent)
	return nil
}
