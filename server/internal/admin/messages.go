package admin

import "net/http"

type messageInput struct {
	Group uint16 `json:"group"`
	To    string `json:"to"` // numéro de série, à la place du groupe
	Text  string `json:"text"`
}

func (a *API) listMessages(w http.ResponseWriter, _ *http.Request, _ string) error {
	reply(w, http.StatusOK, a.messages.List())
	return nil
}

func (a *API) sendMessage(w http.ResponseWriter, r *http.Request, user string) error {
	var in messageInput
	if err := read(w, r, &in); err != nil {
		return err
	}
	if err := a.messages.FromConsole(user, in.Group, in.To, in.Text); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
