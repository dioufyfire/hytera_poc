// Package message garde les messages texte et les distribue : une radio éteinte les reçoit à son retour.
// Il suit aussi, pour chaque radio, si le message est reçu puis lu.
package message

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/dioufyfire/hytera_poc/server/internal/hub"
	"github.com/dioufyfire/hytera_poc/server/internal/proto"
	"github.com/dioufyfire/hytera_poc/server/internal/store"
)

const (
	MaxText    = 200
	maxKept    = 500                // les plus anciens sont effacés
	maxWaiting = 20                 // messages non lus renvoyés à une radio qui arrive
	expiry     = 7 * 24 * time.Hour // au-delà, un message non lu n'est plus renvoyé
)

type Status uint8

const (
	Waiting Status = iota
	Received
	Read
)

// Message vient d'une radio (From) ou de la console (By). Il va à un groupe (Group), à une radio (To),
// ou à la console si les deux sont vides. La console voit tous les messages.
type Message struct {
	ID     uint32            `json:"id"`
	Key    string            `json:"key,omitempty"` // choisie par la radio : un message renvoyé n'en crée pas deux
	From   string            `json:"from,omitempty"`
	By     string            `json:"by,omitempty"`
	Label  string            `json:"label"` // nom affiché de l'expéditeur
	Group  uint16            `json:"group,omitempty"`
	To     string            `json:"to,omitempty"`
	Text   string            `json:"text"`
	At     time.Time         `json:"at"`
	Status map[string]Status `json:"status"` // par radio destinataire
}

type Center struct {
	path  string
	store *store.Store
	hub   *hub.Hub
	log   *slog.Logger

	mu       sync.Mutex
	list     []Message // du plus ancien au plus récent
	changed  bool      // accusés pas encore enregistrés
	revision int
	watchers map[chan struct{}]bool
}

// Open relit les messages enregistrés. Un fichier absent ou abîmé n'empêche pas de démarrer.
func Open(path string, st *store.Store, h *hub.Hub, log *slog.Logger) *Center {
	c := &Center{path: path, store: st, hub: h, log: log, watchers: map[chan struct{}]bool{}}
	raw, err := os.ReadFile(path)
	if err == nil {
		if err = json.Unmarshal(raw, &c.list); err != nil {
			c.list = nil
			os.Rename(path, path+".abime") // gardé pour examen
		}
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Error("messages enregistrés illisibles", "err", err)
	}
	for i := range c.list {
		if c.list[i].Status == nil {
			c.list[i].Status = map[string]Status{}
		}
	}
	return c
}

// FromRadio traite un message envoyé par une radio, à un groupe ou en réponse à un message reçu.
// La radio le renvoie, avec la même clé, jusqu'à recevoir une réponse.
func (c *Center) FromRadio(s *hub.Session, key string, in proto.Text) {
	c.mu.Lock()
	defer c.mu.Unlock()
	answer := func(kind string) { c.hub.Send(s.Device, proto.Message{Type: kind, Key: key}) }
	if slices.ContainsFunc(c.list, func(m Message) bool { return m.From == s.Device && m.Key == key }) {
		answer(proto.TypeTextSent)
		return
	}
	m := Message{Key: key, From: s.Device, Label: s.Label, Text: in.Text}
	if in.Reply != 0 {
		i := c.find(in.Reply)
		if i < 0 || !c.list[i].sentTo(s.Device) {
			answer(proto.TypeTextFailed)
			return
		}
		m.To = c.list[i].From // vide : la console
	} else if slices.Contains(s.Allowed, in.Group) {
		m.Group = in.Group
	} else {
		answer(proto.TypeTextFailed)
		return
	}
	err := c.send(m)
	var invalid store.InvalidError
	switch {
	case err == nil:
		answer(proto.TypeTextSent)
	case errors.As(err, &invalid), errors.Is(err, store.ErrNotFound):
		answer(proto.TypeTextFailed)
	default: // sans réponse, la radio réessaiera
		c.log.Error("message non enregistré", "radio", s.Device, "err", err)
	}
}

// FromConsole envoie un message à un groupe, ou à une radio si to n'est pas vide.
func (c *Center) FromConsole(user string, group uint16, to, text string) error {
	if (group == 0) == (to == "") {
		return store.InvalidError("choisir un groupe ou une radio")
	}
	if group != 0 && !slices.ContainsFunc(c.store.Groups(), func(g store.Group) bool { return g.ID == group }) {
		return store.ErrNotFound
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.send(Message{By: user, Label: c.store.Console().Label, Group: group, To: to, Text: text})
}

func (c *Center) send(m Message) error {
	m.Text = strings.TrimSpace(m.Text)
	switch {
	case m.Text == "":
		return store.InvalidError("le message est vide")
	case utf8.RuneCountInString(m.Text) > MaxText:
		return store.InvalidError(fmt.Sprintf("le message dépasse %d caractères", MaxText))
	case strings.ContainsFunc(m.Text, func(r rune) bool { return unicode.IsControl(r) && r != '\n' }):
		return store.InvalidError("le message contient un caractère interdit")
	}
	m.At, m.Status = time.Now().UTC(), map[string]Status{}
	for _, d := range c.store.Devices() {
		if d.ID == m.To || m.Group != 0 && !d.Disabled && d.ID != m.From && slices.Contains(d.Groups, m.Group) {
			m.Status[d.ID] = Waiting
		}
	}
	if m.To != "" && len(m.Status) == 0 {
		return store.ErrNotFound
	}
	// L'heure sert de numéro : il augmente toujours, même si le fichier a été perdu.
	m.ID = uint32(m.At.Unix())
	if n := len(c.list); n > 0 {
		m.ID = max(m.ID, c.list[n-1].ID+1)
	}
	before := c.list
	c.list = append(slices.Clone(c.list), m)
	c.list = c.list[max(0, len(c.list)-maxKept):]
	if err := c.save(); err != nil {
		c.list = before
		return err
	}
	for device := range m.Status {
		c.hub.Send(device, m.wire())
	}
	c.publish()
	return nil
}

// Connected envoie à une radio qui arrive les messages qu'elle n'a pas lus.
func (c *Center) Connected(s *hub.Session) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var waiting []Message
	for _, m := range c.list {
		status, ok := m.Status[s.Device]
		allowed := m.Group == 0 || slices.Contains(s.Allowed, m.Group)
		if ok && allowed && status != Read && time.Since(m.At) < expiry {
			waiting = append(waiting, m)
		}
	}
	for _, m := range waiting[max(0, len(waiting)-maxWaiting):] {
		c.hub.Send(s.Device, m.wire())
	}
}

// Mark note qu'une radio a reçu ou lu un message.
func (c *Center) Mark(device string, id uint32, status Status) {
	c.mu.Lock()
	defer c.mu.Unlock()
	i := c.find(id)
	if i < 0 {
		return
	}
	if old, ok := c.list[i].Status[device]; ok && status > old {
		c.list[i].Status[device] = status
		c.changed = true
		c.publish()
	}
}

// Forget retire une radio supprimée : une nouvelle radio du même numéro ne recevra pas ses messages.
func (c *Center) Forget(device string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, m := range c.list {
		if _, ok := m.Status[device]; ok {
			delete(m.Status, device)
			c.changed = true
		}
	}
	c.publish()
}

// List renvoie une copie des messages, du plus ancien au plus récent.
func (c *Center) List() []Message {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := append([]Message{}, c.list...)
	for i := range out {
		out[i].Key = ""
		out[i].Status = maps.Clone(out[i].Status)
	}
	return out
}

// Purge efface les messages plus vieux que la durée de conservation de l'enregistrement (90 jours par
// défaut), comme l'historique et les trajets.
func (c *Center) Purge() {
	limit := time.Now().AddDate(0, 0, -c.store.Recording().Days)
	c.mu.Lock()
	defer c.mu.Unlock()
	kept := slices.DeleteFunc(slices.Clone(c.list), func(m Message) bool { return m.At.Before(limit) })
	if len(kept) == len(c.list) {
		return
	}
	before := c.list
	c.list = kept
	if err := c.save(); err != nil {
		c.list = before
		c.log.Error("messages anciens non effacés", "err", err)
		return
	}
	c.log.Info("messages anciens effacés", "nombre", len(before)-len(kept))
	c.publish()
}

// Revision change avec chaque message et chaque accusé.
func (c *Center) Revision() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.revision
}

// Watch prévient à chaque changement, jusqu'à l'appel de stop.
func (c *Center) Watch() (changes <-chan struct{}, stop func()) {
	w := make(chan struct{}, 1)
	c.mu.Lock()
	c.watchers[w] = true
	c.mu.Unlock()
	return w, func() {
		c.mu.Lock()
		delete(c.watchers, w)
		c.mu.Unlock()
	}
}

// Save enregistre les accusés reçus depuis la dernière fois. Les messages, eux, le sont tout de suite.
func (c *Center) Save() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.changed {
		return
	}
	if err := c.save(); err != nil {
		c.log.Error("accusés non enregistrés", "err", err)
	}
}

func (c *Center) save() error {
	raw, err := json.Marshal(c.list)
	if err != nil {
		return err
	}
	if err := writeFile(c.path, raw); err != nil {
		return err
	}
	c.changed = false
	return nil
}

// writeFile écrit à côté puis renomme : le fichier n'est jamais à moitié écrit.
func writeFile(path string, raw []byte) error {
	f, err := os.OpenFile(path+".tmp", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(raw)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

func (c *Center) find(id uint32) int {
	return slices.IndexFunc(c.list, func(m Message) bool { return m.ID == id })
}

func (c *Center) publish() {
	c.revision++
	for w := range c.watchers {
		select {
		case w <- struct{}{}:
		default: // un signal attend déjà
		}
	}
}

func (m Message) sentTo(device string) bool {
	_, ok := m.Status[device]
	return ok
}

func (m Message) wire() proto.Message {
	return proto.Message{Type: proto.TypeText, Text: &proto.Text{
		ID: m.ID, Label: m.Label, Group: m.Group, Text: m.Text, Age: int(time.Since(m.At).Seconds()),
	}}
}
