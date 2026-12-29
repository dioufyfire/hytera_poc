package admin

import (
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/store"
	"github.com/dioufyfire/hytera_poc/server/internal/watch"
)

const maxReportDays = 92

// deviceReport résume l'activité d'une radio sur la période.
type deviceReport struct {
	ID     string  `json:"id"`
	Label  string  `json:"label"`
	Talks  int     `json:"talks"`   // prises de parole, tous groupes
	TalkMs int64   `json:"talk_ms"` // durée de parole
	Calls  int     `json:"calls"`   // appels privés passés
	SOS    int     `json:"sos"`
	Alerts int     `json:"alerts"` // alertes automatiques
	Meters float64 `json:"meters"` // chemin parcouru
}

type report struct {
	From    string         `json:"from"` // jours compris, AAAA-MM-JJ en temps universel
	To      string         `json:"to"`
	Devices []deviceReport `json:"devices"`
	Alarms  []alarmState   `json:"alarms"` // SOS de la période, du plus ancien au plus récent
	Alerts  []watch.Alert  `json:"alerts"` // de même
}

// showReport rassemble l'activité des radios d'un groupe, ou de toutes, du jour from au jour to compris.
func (a *API) showReport(w http.ResponseWriter, r *http.Request, user string) error {
	q := r.URL.Query()
	first, err1 := time.Parse(time.DateOnly, q.Get("from"))
	last, err2 := time.Parse(time.DateOnly, q.Get("to"))
	if err1 != nil || err2 != nil || last.Before(first) {
		return store.InvalidError("période invalide")
	}
	if last.Sub(first) >= maxReportDays*24*time.Hour {
		return store.InvalidError("choisir une période de " + strconv.Itoa(maxReportDays) + " jours au plus")
	}
	end := last.Add(24 * time.Hour) // fin du dernier jour
	group := uint16(0)
	if v := q.Get("group"); v != "" {
		g, err := strconv.ParseUint(v, 10, 16)
		if err != nil {
			return store.InvalidError("groupe illisible")
		}
		group = uint16(g)
	}

	out := report{From: first.Format(time.DateOnly), To: last.Format(time.DateOnly), Devices: []deviceReport{}, Alarms: []alarmState{}}
	index := map[string]int{}
	for _, d := range a.store.Devices() {
		if group == 0 || slices.Contains(d.Groups, group) {
			index[d.ID] = len(out.Devices)
			out.Devices = append(out.Devices, deviceReport{ID: d.ID, Label: d.Label})
		}
	}
	at := func(device string) *deviceReport {
		if i, ok := index[device]; ok {
			return &out.Devices[i]
		}
		return nil
	}
	for _, row := range a.stats.Between(first, last, 0).Rows {
		if d := at(row.Device); d != nil {
			d.Talks += row.Talks
			d.TalkMs += row.Ms
			d.Calls += row.Calls
		}
	}
	for _, v := range a.store.Alarms() {
		d := at(v.Device)
		if d == nil || v.RaisedAt.Before(first) || !v.RaisedAt.Before(end) {
			continue
		}
		d.SOS++
		s := alarmState{ID: v.ID, Device: v.Device, Label: v.Label, Holder: a.store.HolderAt(v.Device, v.RaisedAt), Group: v.Group, Reason: v.Reason, RaisedAt: v.RaisedAt, AckedBy: v.AckedBy}
		if !v.Active() {
			s.AckedAt = &v.AckedAt
		}
		out.Alarms = append(out.Alarms, s)
	}
	alerts, err := a.alerts.Between(first, end)
	if err != nil {
		return err
	}
	out.Alerts = slices.DeleteFunc(alerts, func(v watch.Alert) bool { return at(v.Device) == nil })
	for _, v := range out.Alerts {
		at(v.Device).Alerts++
	}
	meters, err := a.tracks.Distances(first, last)
	if err != nil {
		return err
	}
	for device, m := range meters {
		if d := at(device); d != nil {
			d.Meters = m
		}
	}
	a.audit(r, user, "rapport", out.From+" "+out.To)
	reply(w, http.StatusOK, out)
	return nil
}
