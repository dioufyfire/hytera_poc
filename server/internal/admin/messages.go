package admin

import (
	"net/http"

	"github.com/dioufyfire/hytera_poc/server/internal/message"
)

type messageInput struct {
	Group uint16 `json:"group"`
	To    string `json:"to"` // numéro de série, à la place du groupe
	Text  string `json:"text"`
}

// messageEntry ajoute l'employé ou le lieu à qui la radio était affectée quand elle a écrit.
type messageEntry struct {
	message.Message
	FromHolder string `json:"from_holder,omitempty"`
}

func (a *API) listMessages(w http.ResponseWriter, _ *http.Request, _ string) error {
	list := a.messages.List()
	out := make([]messageEntry, len(list))
	for i, m := range list {
		out[i].Message = m
		if m.From != "" {
			out[i].FromHolder = a.store.HolderAt(m.From, m.At)
		}
	}
	reply(w, http.StatusOK, out)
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
