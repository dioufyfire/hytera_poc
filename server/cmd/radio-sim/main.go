// radio-sim remplace une radio pendant les essais. Elle écoute un groupe et renvoie chaque
// message reçu. Avec -talk, elle parle d'abord pendant la durée donnée (trames factices).
//
// Le jeton est lu dans la variable PTT_TOKEN pour ne pas apparaître dans la liste des processus.
package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"flag"
	"log"
	"os"
	"os/signal"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/client"
	"github.com/dioufyfire/hytera_poc/server/internal/proto"
)

const frame = 60 * time.Millisecond

func main() {
	url := flag.String("url", "wss://127.0.0.1:8443/v1/radio", "adresse du serveur")
	device := flag.String("device", "", "numéro de série")
	group := flag.Uint("group", 1, "groupe")
	ca := flag.String("ca", "", "certificat de test du serveur")
	noUDP := flag.Bool("no-udp", false, "voix sur la connexion sécurisée au lieu de l'UDP")
	talk := flag.Duration("talk", 0, "parler pendant cette durée au démarrage")
	call := flag.String("call", "", "nom d'une radio connectée à appeler en privé au démarrage")
	answer := flag.String("answer", "", "réponse à envoyer à chaque message écrit reçu")
	sos := flag.Bool("sos", false, "déclencher un SOS au démarrage")
	lat := flag.Float64("lat", 0, "latitude à envoyer, avec -lon")
	lon := flag.Float64("lon", 0, "longitude à envoyer")
	level := flag.Int("battery", -1, "niveau de batterie à envoyer, en pourcentage")
	flag.Parse()

	conf := &tls.Config{}
	if *ca != "" {
		pem, err := os.ReadFile(*ca)
		if err != nil {
			log.Fatal(err)
		}
		conf.RootCAs = x509.NewCertPool()
		if !conf.RootCAs.AppendCertsFromPEM(pem) {
			log.Fatalf("%s : certificat illisible", *ca)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	control := make(chan proto.Message, 64)
	voice := make(chan proto.Frame, 1024)
	c, err := client.Dial(ctx, client.Options{
		URL: *url, TLS: conf, Device: *device, Token: os.Getenv("PTT_TOKEN"), NoUDP: *noUDP,
		OnControl: func(m proto.Message) { control <- m },
		OnVoice:   func(f proto.Frame, _ bool) { voice <- f },
	})
	if err != nil {
		log.Fatal(err)
	}
	defer c.Close()
	send := func(m proto.Message) {
		if err := c.Send(m); err != nil {
			log.Printf("envoi : %v", err)
		}
	}
	send(proto.Message{Type: proto.TypeJoin, Group: uint16(*group)})

	channel, called := uint16(*group), false
	var message [][]byte // reçu, à renvoyer
	var pending [][]byte // à dire dès que la parole est accordée
	for range int(*talk / frame) {
		pending = append(pending, make([]byte, 120))
	}
	for {
		select {
		case <-c.Done():
			log.Print("connexion fermée")
			return
		case f := <-voice:
			message = append(message, f.Opus)
		case m := <-control:
			switch m.Type {
			case proto.TypeCallStarted:
				log.Printf("appel privé avec %s", m.Speaker.Label)
				channel = m.Group
			case proto.TypeContacts:
				for _, o := range m.Contacts {
					if o.Label == *call {
						send(proto.Message{Type: proto.TypeCall, Session: o.Session})
					}
				}
			case proto.TypeJoined:
				channel = m.Group
				if *call != "" && !called {
					called = true
					send(proto.Message{Type: proto.TypeContacts})
				}
				log.Printf("dans le groupe %d", m.Group)
				if *level >= 0 {
					send(proto.Message{Type: proto.TypeBattery, Battery: &proto.Battery{Level: *level}})
				}
				if *lat != 0 || *lon != 0 {
					send(proto.Message{Type: proto.TypePosition, Position: &proto.Position{Lat: *lat, Lon: *lon, Accuracy: 12}})
				}
				if *sos {
					send(proto.Message{Type: proto.TypeSOS, Key: rand.Text()})
				}
				if len(pending) > 0 {
					time.Sleep(time.Second) // laisse l'UDP s'établir
					send(proto.Message{Type: proto.TypeRequest})
				}
			case proto.TypePresence:
				log.Printf("en ligne : %v", m.Online)
			case proto.TypeTaken:
				if m.All {
					log.Printf("annonce générale de %s", m.Speaker.Label)
				} else {
					log.Printf("%s parle", m.Speaker.Label)
				}
				message = nil
			case proto.TypeIdle:
				time.Sleep(400 * time.Millisecond) // derniers paquets et retour en écoute
				for len(voice) > 0 {
					message = append(message, (<-voice).Opus)
				}
				if len(message) == 0 {
					continue
				}
				log.Printf("message de %d trames reçu, je le renvoie", len(message))
				pending, message = message, nil
				send(proto.Message{Type: proto.TypeRequest})
			case proto.TypeGranted:
				log.Printf("parole accordée, udp=%v", c.UDPReady())
				next := time.Now()
				for i, opus := range pending {
					if err := c.Voice(channel, uint32(i), opus); err != nil {
						log.Printf("voix : %v", err)
						break
					}
					next = next.Add(frame)
					time.Sleep(time.Until(next))
				}
				pending = nil
				send(proto.Message{Type: proto.TypeRelease})
			case proto.TypeText:
				log.Printf("message de %s : %s", m.Text.Label, m.Text.Text)
				send(proto.Message{Type: proto.TypeTextRead, Text: &proto.Text{ID: m.Text.ID}})
				if *answer != "" {
					send(proto.Message{Type: proto.TypeText, Key: rand.Text(), Text: &proto.Text{Reply: m.Text.ID, Text: *answer}})
				}
			case proto.TypeSOS, proto.TypeSOSReceived, proto.TypeSOSCleared:
				log.Printf("%s : alerte %d de %s %s", m.Type, m.Alarm.ID, m.Alarm.Label, m.By)
			default:
				log.Printf("%s %s%s", m.Type, m.Code, m.Reason)
			}
		}
	}
}
