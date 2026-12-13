package admin

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/store"
)

const (
	recentAcked = 10 // alertes déjà traitées montrées dans la console
	heartbeat   = 20 * time.Second
)

type alarmState struct {
	ID       uint32     `json:"id"`
	Device   string     `json:"device"`
	Label    string     `json:"label"`
	Group    uint16     `json:"group"`
	RaisedAt time.Time  `json:"raised_at"`
	AckedBy  string     `json:"acked_by,omitempty"`
	AckedAt  *time.Time `json:"acked_at,omitempty"` // absent : en cours
}

func (a *API) recentAlarms() []alarmState {
	out, acked := []alarmState{}, 0
	for _, v := range slices.Backward(a.store.Alarms()) {
		s := alarmState{ID: v.ID, Device: v.Device, Label: v.Label, Group: v.Group, RaisedAt: v.RaisedAt, AckedBy: v.AckedBy}
		if !v.Active() {
			if acked++; acked > recentAcked {
				continue
			}
			s.AckedAt = &v.AckedAt
		}
		out = append(out, s)
	}
	return out
}

func (a *API) ackAlarm(w http.ResponseWriter, r *http.Request, user string) error {
	id, err := strconv.ParseUint(r.PathValue("id"), 10, 32)
	if err != nil {
		return store.ErrNotFound
	}
	if err := a.alarms.Ack(uint32(id), user); err != nil {
		return err
	}
	a.audit(user, "prise en charge SOS", id)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// events garde une réponse ouverte et y écrit une ligne à chaque changement d'alerte ou de message. Le navigateur la
// reçoit tout de suite, même quand l'onglet est en arrière-plan, où ses minuteries sont ralenties.
func (a *API) events(w http.ResponseWriter, r *http.Request, _ string) error {
	changes, stop := a.alarms.Watch()
	defer stop()
	messages, stopMessages := a.messages.Watch()
	defer stopMessages()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	out := http.NewResponseController(w)
	tick := time.NewTicker(heartbeat)
	defer tick.Stop()
	line := "data: ok\n\n"
	for {
		if _, err := fmt.Fprint(w, line); err != nil {
			return nil
		}
		if out.Flush() != nil {
			return nil
		}
		select {
		case <-r.Context().Done():
			return nil
		case <-changes:
			line = "data: alarm\n\n"
		case <-messages:
			line = "data: message\n\n"
		case <-tick.C: // garde la liaison ouverte et vérifie que l'administrateur est toujours connecté
			line = ": \n\n"
		}
		if _, ok := a.sessions.user(r); !ok {
			return nil
		}
	}
}
