package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"time"

	"github.com/coder/websocket"

	"github.com/dioufyfire/hytera_poc/server/internal/hub"
	"github.com/dioufyfire/hytera_poc/server/internal/proto"
)

const checkEvery = 10 * time.Second

// Console relie un administrateur à un groupe, pour écouter et parler depuis son navigateur. Pour le hub,
// c'est une radio de plus, limitée à ce groupe, dont la voix passe toujours par la WebSocket.
// Avec device au lieu de group, il appelle cette radio en privé. Avec desk, il attend qu'une radio l'appelle, sans
// rien écouter d'autre. Sans rien de tout cela, il fait une annonce générale : sa parole est donnée dans tous les
// groupes à la fois.
//
// L'appelant a vérifié l'administrateur. valid dit s'il est toujours connecté à la console.
func (s *Server) Console(w http.ResponseWriter, r *http.Request, user string, group uint16, device string, desk bool, valid func() bool) {
	// Accept refuse une page d'un autre site : le cookie ne suffit donc pas pour ouvrir le micro ou écouter.
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ws.SetReadLimit(readLimit)

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	voice := s.store.Console()
	c := &conn{
		session: &hub.Session{
			// Aucun numéro de série ne contient « : », et chaque onglet a le sien.
			Device: "console:" + rand.Text(), Label: voice.Label, User: user, Priority: voice.Priority, CallAny: true, Desk: desk,
		},
		out: make(chan outgoing, queueSize), cancel: cancel,
	}
	if group != 0 {
		c.session.Allowed = []uint16{group}
	}
	s.hub.Connect(c.session, c, func() {})
	defer s.hub.Disconnect(c.session)
	announce := group == 0 && device == "" && !desk
	log := s.log.With("admin", user, "groupe", group, "appel", device, "annonce", announce, "attente", desk)
	log.Info("console à l'écoute")
	defer log.Info("console partie")
	if device != "" {
		s.hub.CallDevice(c.session, device)
	} else if group != 0 {
		s.hub.Join(c.session, group)
	}

	go func() {
		defer cancel()
		c.writeLoop(ctx, ws, pingEvery)
	}()
	go func() {
		check := time.NewTicker(checkEvery)
		defer check.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-check.C:
				if !valid() {
					cancel()
				}
			}
		}
	}()

	for {
		kind, data, err := ws.Read(ctx)
		if err != nil {
			return
		}
		if kind == websocket.MessageBinary {
			if f, err := proto.DecodeFrame(data); err == nil && f.Kind == proto.KindVoice {
				s.hub.Voice(c.session, f)
			}
			continue
		}
		var m proto.Message
		if json.Unmarshal(data, &m) != nil {
			continue
		}
		switch m.Type {
		case proto.TypeRequest:
			if announce {
				log.Info("annonce générale")
				s.hub.Announce(c.session)
			} else {
				s.hub.Request(c.session)
			}
		case proto.TypeRelease:
			s.hub.Release(c.session)
		case proto.TypeHangUp:
			s.hub.HangUp(c.session)
		}
	}
}
