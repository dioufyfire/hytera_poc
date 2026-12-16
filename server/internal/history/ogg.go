package history

import (
	"encoding/binary"
	"time"
)

// Écrit la voix Opus dans un fichier Ogg (RFC 3533 et 7845), que les navigateurs et les lecteurs
// audio savent lire sans la décoder ni la réencoder ici.

const (
	preSkip     = 312 // retard de l'encodeur Opus, en échantillons à 48 kHz
	packetsPage = 50  // au plus, environ 3 secondes par page
)

var crcTable = func() (t [256]uint32) {
	for i := range t {
		r := uint32(i) << 24
		for range 8 {
			if r&0x80000000 != 0 {
				r = r<<1 ^ 0x04c11db7
			} else {
				r <<= 1
			}
		}
		t[i] = r
	}
	return
}()

type oggWriter struct {
	out    []byte
	serial uint32
	page   uint32
}

// add écrit une page. granule est la position de la fin de la page, flags vaut 2 au début et 4 à la fin.
func (o *oggWriter) add(flags byte, granule uint64, packets ...[]byte) {
	var lacing, body []byte
	for _, p := range packets {
		for n := len(p); ; n -= 255 {
			lacing = append(lacing, byte(min(n, 255)))
			if n < 255 {
				break
			}
		}
		body = append(body, p...)
	}
	start := len(o.out)
	o.out = append(o.out, 'O', 'g', 'g', 'S', 0, flags)
	o.out = binary.LittleEndian.AppendUint64(o.out, granule)
	o.out = binary.LittleEndian.AppendUint32(o.out, o.serial)
	o.out = binary.LittleEndian.AppendUint32(o.out, o.page)
	o.out = append(o.out, 0, 0, 0, 0, byte(len(lacing)))
	o.out = append(append(o.out, lacing...), body...)
	var crc uint32
	for _, b := range o.out[start:] {
		crc = crc<<8 ^ crcTable[byte(crc>>24)^b]
	}
	binary.LittleEndian.PutUint32(o.out[start+22:], crc)
	o.page++
}

// encodeOgg range des paquets Opus mono dans un fichier complet.
func encodeOgg(serial uint32, packets [][]byte) []byte {
	o := &oggWriter{serial: serial}
	head := append([]byte("OpusHead"), 1, 1) // version, canaux
	head = binary.LittleEndian.AppendUint16(head, preSkip)
	head = binary.LittleEndian.AppendUint32(head, 16000) // débit d'origine, pour information
	o.add(2, 0, append(head, 0, 0, 0))
	tags := append([]byte("OpusTags"), 7, 0, 0, 0)
	o.add(0, 0, append(append(tags, "PoC Pro"...), 0, 0, 0, 0))

	granule, page, lacing := uint64(0), [][]byte{}, 0
	for i, p := range packets {
		_, d := frames(p)
		granule += uint64(d * 48 / time.Millisecond)
		page = append(page, p)
		lacing += len(p)/255 + 1
		last := i == len(packets)-1
		if last || len(page) == packetsPage || lacing > 250-maxLacing {
			flags := byte(0)
			if last {
				flags = 4
			}
			o.add(flags, granule, page...)
			page, lacing = nil, 0
		}
	}
	return o.out
}

const maxLacing = 4 // segments du plus gros paquet possible : 1000 octets

// frames lit l'en-tête d'un paquet Opus (RFC 6716, partie 3.1) : nombre de trames et durée totale.
// Renvoie 0 si le paquet est invalide.
func frames(p []byte) (count int, total time.Duration) {
	if len(p) == 0 {
		return 0, 0
	}
	config := p[0] >> 3
	var one time.Duration
	switch {
	case config < 12: // SILK
		one = []time.Duration{10, 20, 40, 60}[config&3] * time.Millisecond
	case config < 16: // hybride
		one = []time.Duration{10, 20}[config&1] * time.Millisecond
	default: // CELT
		one = 2500 * time.Microsecond << (config & 3)
	}
	switch p[0] & 3 {
	case 0:
		count = 1
	case 1, 2:
		count = 2
	case 3:
		if len(p) < 2 {
			return 0, 0
		}
		count = int(p[1] & 63)
	}
	if total = time.Duration(count) * one; total > 120*time.Millisecond {
		return 0, 0
	}
	return count, total
}

// lost fabrique un paquet de la même durée que p, dont les trames sont vides : le lecteur comble le trou.
func lost(p []byte) []byte {
	count, _ := frames(p)
	return []byte{p[0] | 3, byte(count)}
}

// decodeOgg relit les paquets Opus d'un fichier écrit par encodeOgg, sans les deux en-têtes.
func decodeOgg(data []byte) [][]byte {
	var packets [][]byte
	var current []byte
	for len(data) >= 27 && string(data[:4]) == "OggS" {
		segments := int(data[26])
		if len(data) < 27+segments {
			break
		}
		lacing := data[27 : 27+segments]
		body := data[27+segments:]
		for _, n := range lacing {
			if int(n) > len(body) {
				return packets[min(2, len(packets)):]
			}
			current = append(current, body[:n]...)
			body = body[n:]
			if n < 255 {
				packets = append(packets, current)
				current = nil
			}
		}
		data = body
	}
	return packets[min(2, len(packets)):]
}
