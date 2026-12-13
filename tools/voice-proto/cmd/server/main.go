// Serveur de voix du prototype : relaie l'Opus dans chaque groupe, une personne à la fois.
package main

import (
	"errors"
	"flag"
	"log"
	"net"
	"net/netip"
	"os"
	"time"

	"github.com/dioufyfire/hytera_poc/tools/voice-proto/wire"
)

func main() {
	listen := flag.String("listen", ":50001", "adresse UDP d'écoute")
	flag.Parse()

	addr, err := net.ResolveUDPAddr("udp4", *listen)
	if err != nil {
		log.Fatal(err)
	}
	conn, err := net.ListenUDP("udp4", addr)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("serveur prêt sur %s", conn.LocalAddr())

	r := newRelay(func(to netip.AddrPort, data []byte) {
		if _, err := conn.WriteToUDPAddrPort(data, to); err != nil {
			log.Printf("envoi vers %s : %v", to, err)
		}
	})
	buf := make([]byte, wire.MaxPacket)
	for {
		// L'échéance garantit que expire() tourne même sans trafic.
		conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
		n, from, err := conn.ReadFromUDPAddrPort(buf)
		now := time.Now()
		if err == nil {
			r.handle(from, buf[:n], now)
		} else if !errors.Is(err, os.ErrDeadlineExceeded) {
			log.Printf("lecture : %v", err)
		}
		r.expire(now)
	}
}
