// Correspondant de test : remplace la deuxième radio.
//
// Mode perroquet (défaut) : il écoute le groupe 1 et renvoie chaque message une fois terminé.
// Mode -live : il recopie aussitôt le groupe 1 vers le groupe 2, pour mesurer la latence.
package main

import (
	"flag"
	"log"
	"net"
	"time"

	"github.com/dioufyfire/hytera_poc/tools/voice-proto/wire"
)

const (
	senderID    = 999
	frame       = 60 * time.Millisecond
	listenGroup = 1
	liveGroup   = 2
)

func main() {
	server := flag.String("server", "127.0.0.1:50001", "adresse du serveur")
	live := flag.Bool("live", false, "recopie immédiate du groupe 1 vers le groupe 2")
	flag.Parse()

	conn, err := net.Dial("udp4", *server)
	if err != nil {
		log.Fatal(err)
	}
	send := func(kind, group byte, seq uint32, payload []byte) {
		p := wire.Packet{Type: kind, Group: group, Sender: senderID, Seq: seq, Payload: payload}
		if _, err := conn.Write(p.Encode()); err != nil {
			log.Printf("envoi : %v", err)
		}
	}

	incoming := make(chan wire.Packet, 100)
	go receive(conn, incoming)

	send(wire.Join, listenGroup, 0, nil)
	send(wire.Join, liveGroup, 0, nil)
	keepAlive := time.Tick(5 * time.Second)
	log.Printf("correspondant prêt, live=%v", *live)

	var message [][]byte
	for {
		select {
		case <-keepAlive:
			send(wire.Join, listenGroup, 0, nil)
			send(wire.Join, liveGroup, 0, nil)
		case p := <-incoming:
			switch {
			case p.Group != listenGroup:
			case *live && p.Type == wire.Voice:
				if p.Seq == 0 {
					send(wire.Request, liveGroup, 0, nil)
				}
				send(wire.Voice, liveGroup, p.Seq, p.Payload)
			case *live && p.Type == wire.Idle:
				send(wire.Release, liveGroup, 0, nil)
			case p.Type == wire.Voice:
				message = append(message, p.Payload)
			case p.Type == wire.Idle && len(message) > 0:
				log.Printf("message de %d paquets, je le renvoie", len(message))
				time.Sleep(400 * time.Millisecond) // laisse la radio repasser en écoute
				send(wire.Request, listenGroup, 0, nil)
				for i, payload := range message {
					send(wire.Voice, listenGroup, uint32(i), payload)
					time.Sleep(frame)
				}
				send(wire.Release, listenGroup, 0, nil)
				message = nil
			}
		}
	}
}

func receive(conn net.Conn, out chan<- wire.Packet) {
	for {
		buf := make([]byte, wire.MaxPacket)
		n, err := conn.Read(buf)
		if err != nil {
			log.Printf("lecture : %v", err)
			time.Sleep(time.Second)
			continue
		}
		if p, ok := wire.Decode(buf[:n]); ok {
			out <- p
		}
	}
}
