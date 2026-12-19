package admin

import (
	"io"
	"net/http"

	"github.com/dioufyfire/hytera_poc/server/internal/store"
)

// brandReply est montré avant la connexion, sur la page d'accueil.
type brandReply struct {
	store.Brand
	Logo string `json:"logo"` // version du logo, vide s'il n'y en a pas
}

func (a *API) showBrand(w http.ResponseWriter, _ *http.Request) {
	reply(w, http.StatusOK, brandReply{a.store.Brand(), a.store.LogoVersion()})
}

func (a *API) showLogo(w http.ResponseWriter, r *http.Request) {
	data, kind := a.store.Logo()
	if data == nil {
		fail(w, http.StatusNotFound, "pas de logo")
		return
	}
	w.Header().Set("Content-Type", kind)
	// L'adresse porte la version : une nouvelle image aura une autre adresse.
	if r.URL.Query().Get("v") != "" {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Write(data)
}

func (a *API) setBrand(w http.ResponseWriter, r *http.Request, user string) error {
	var in store.Brand
	if err := read(w, r, &in); err != nil {
		return err
	}
	if err := a.store.SetBrand(in); err != nil {
		return err
	}
	a.audit(r, user, "personnalisation", in.Name)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *API) setLogo(w http.ResponseWriter, r *http.Request, user string) error {
	image, err := io.ReadAll(http.MaxBytesReader(w, r.Body, store.MaxLogo+1))
	if err != nil && len(image) <= store.MaxLogo {
		return store.InvalidError("logo illisible")
	}
	if err := a.store.SetLogo(image); err != nil {
		return err
	}
	a.audit(r, user, "nouveau logo", len(image))
	reply(w, http.StatusOK, brandReply{a.store.Brand(), a.store.LogoVersion()})
	return nil
}

func (a *API) removeLogo(w http.ResponseWriter, r *http.Request, user string) error {
	if err := a.store.RemoveLogo(); err != nil {
		return err
	}
	a.audit(r, user, "suppression logo", "")
	w.WriteHeader(http.StatusNoContent)
	return nil
}
