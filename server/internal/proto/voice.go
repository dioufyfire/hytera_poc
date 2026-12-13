package proto

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"errors"
)

// Contenu des trames voix, en clair. Il circule chiffré en UDP, ou tel quel
// dans une trame binaire de la WebSocket (déjà protégée par TLS).
const (
	KindHello = 0 // radio : annonce son adresse UDP ; serveur : confirme
	KindVoice = 1
)

// Frame est une trame voix : 60 ms d'Opus.
type Frame struct {
	Kind    byte
	Group   uint16
	Speaker uint32 // session de l'orateur, rempli par le serveur
	Seq     uint32
	Opus    []byte
}

const (
	frameHeader = 11
	// MaxOpus : 60 ms à 24 kbit/s font 180 octets, la marge couvre les pointes.
	MaxOpus = 1000
	// MaxDatagram est la taille maximale d'un paquet UDP du protocole.
	MaxDatagram = packetHeader + frameHeader + MaxOpus + 16
)

var ErrFrame = errors.New("trame voix invalide")

func (f Frame) Encode() []byte {
	b := make([]byte, frameHeader, frameHeader+len(f.Opus))
	b[0] = f.Kind
	binary.BigEndian.PutUint16(b[1:], f.Group)
	binary.BigEndian.PutUint32(b[3:], f.Speaker)
	binary.BigEndian.PutUint32(b[7:], f.Seq)
	return append(b, f.Opus...)
}

// DecodeFrame : Opus pointe dans b.
func DecodeFrame(b []byte) (Frame, error) {
	if len(b) < frameHeader || len(b) > frameHeader+MaxOpus {
		return Frame{}, ErrFrame
	}
	return Frame{
		Kind:    b[0],
		Group:   binary.BigEndian.Uint16(b[1:]),
		Speaker: binary.BigEndian.Uint32(b[3:]),
		Seq:     binary.BigEndian.Uint32(b[7:]),
		Opus:    b[frameHeader:],
	}, nil
}

// Paquet UDP : version (1) | session (4) | compteur (8) | trame chiffrée AES-128-GCM.
// L'en-tête est authentifié. Le nonce est formé du sens et du compteur, donc jamais réutilisé
// tant que la clé appartient à une seule session et que chaque côté incrémente son compteur.
const (
	packetVersion = 1
	packetHeader  = 13
	KeySize       = 16
)

// Sens du paquet, inclus dans le nonce : les deux côtés partagent la même clé.
const (
	ToServer byte = 1
	ToDevice byte = 2
)

type Cipher struct{ aead cipher.AEAD }

func NewCipher(key []byte) (*Cipher, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Cipher{aead}, nil
}

func nonce(direction byte, counter uint64) []byte {
	n := make([]byte, 12)
	n[0] = direction
	binary.BigEndian.PutUint64(n[4:], counter)
	return n
}

// Seal chiffre une trame encodée. Un compteur ne doit jamais servir deux fois dans le même sens.
func (c *Cipher) Seal(direction byte, session uint32, counter uint64, frame []byte) []byte {
	h := make([]byte, packetHeader, packetHeader+len(frame)+c.aead.Overhead())
	h[0] = packetVersion
	binary.BigEndian.PutUint32(h[1:], session)
	binary.BigEndian.PutUint64(h[5:], counter)
	return c.aead.Seal(h, nonce(direction, counter), frame, h)
}

// Open vérifie et déchiffre un paquet dont l'en-tête a été lu par ParseHeader.
func (c *Cipher) Open(direction byte, counter uint64, packet []byte) ([]byte, error) {
	if len(packet) < packetHeader {
		return nil, ErrFrame
	}
	return c.aead.Open(nil, nonce(direction, counter), packet[packetHeader:], packet[:packetHeader])
}

// ParseHeader lit la session et le compteur, encore non vérifiés à ce stade.
func ParseHeader(packet []byte) (session uint32, counter uint64, ok bool) {
	if len(packet) < packetHeader || packet[0] != packetVersion {
		return 0, 0, false
	}
	return binary.BigEndian.Uint32(packet[1:]), binary.BigEndian.Uint64(packet[5:]), true
}

// Replay refuse les paquets déjà vus, en tolérant un désordre de 64 paquets.
type Replay struct {
	max  uint64
	seen uint64 // bit i : le compteur max-i a été vu
}

// Accept renvoie false si le compteur est déjà passé ou trop ancien.
// newest indique que c'est le plus récent reçu. À n'appeler qu'après déchiffrement réussi.
func (r *Replay) Accept(counter uint64) (ok, newest bool) {
	if counter == 0 { // les compteurs commencent à 1
		return false, false
	}
	if counter > r.max {
		shift := counter - r.max
		if shift >= 64 {
			r.seen = 0
		} else {
			r.seen <<= shift
		}
		r.seen |= 1
		r.max = counter
		return true, true
	}
	back := r.max - counter
	if back >= 64 || r.seen&(1<<back) != 0 {
		return false, false
	}
	r.seen |= 1 << back
	return true, false
}
