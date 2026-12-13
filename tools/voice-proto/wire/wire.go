// Package wire décrit les paquets UDP échangés entre le serveur et les clients.
//
// Prototype de la phase 0 : pas d'authentification ni de chiffrement.
// À utiliser uniquement sur un réseau local.
package wire

import "encoding/binary"

// Types de paquets.
const (
	Join    = 1 // client → serveur : rejoindre le groupe, répété toutes les 5 s
	Request = 2 // client → serveur : demander la parole
	Granted = 3 // serveur → client : parole accordée
	Denied  = 4 // serveur → client : parole refusée
	Release = 5 // client → serveur : rendre la parole
	Voice   = 6 // client → serveur → groupe : 60 ms de voix Opus
	Idle    = 7 // serveur → groupe : la parole est libre
)

// HeaderSize est la taille de l'en-tête : type (1), groupe (1), émetteur (4), séquence (4).
const HeaderSize = 10

// MaxPacket dépasse largement 60 ms d'Opus à 24 kbit/s (180 octets).
const MaxPacket = 1400

type Packet struct {
	Type    byte
	Group   byte
	Sender  uint32
	Seq     uint32
	Payload []byte
}

func (p Packet) Encode() []byte {
	b := make([]byte, HeaderSize, HeaderSize+len(p.Payload))
	b[0], b[1] = p.Type, p.Group
	binary.BigEndian.PutUint32(b[2:], p.Sender)
	binary.BigEndian.PutUint32(b[6:], p.Seq)
	return append(b, p.Payload...)
}

// Decode renvoie false si le paquet est trop court. Payload pointe dans b.
func Decode(b []byte) (Packet, bool) {
	if len(b) < HeaderSize {
		return Packet{}, false
	}
	return Packet{
		Type:    b[0],
		Group:   b[1],
		Sender:  binary.BigEndian.Uint32(b[2:]),
		Seq:     binary.BigEndian.Uint32(b[6:]),
		Payload: b[HeaderSize:],
	}, true
}
