// Package totp calcule les codes à six chiffres des applications d'authentification (RFC 6238),
// avec les réglages que toutes acceptent : SHA-1, 30 secondes, 6 chiffres.
package totp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	period = 30
	drift  = 1 // codes voisins acceptés, pour un téléphone un peu en avance ou en retard
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewSecret renvoie une clé neuve de 160 bits, en base32.
func NewSecret() string {
	key := make([]byte, 20)
	rand.Read(key) // ne renvoie jamais d'erreur
	return b32.EncodeToString(key)
}

func step(at time.Time) int64 { return at.Unix() / period }

func code(key []byte, step int64) string {
	mac := hmac.New(sha1.New, key)
	binary.Write(mac, binary.BigEndian, step)
	sum := mac.Sum(nil)
	n := binary.BigEndian.Uint32(sum[sum[len(sum)-1]&15:]) & 0x7fffffff
	return fmt.Sprintf("%06d", n%1_000_000)
}

// Code donne le code affiché par l'application à cet instant.
func Code(secret string, at time.Time) (string, error) {
	key, err := b32.DecodeString(secret)
	if err != nil {
		return "", err
	}
	return code(key, step(at)), nil
}

// Check vérifie un code. used est la période renvoyée pour le dernier code accepté, 0 au début :
// un code ne sert qu'une fois, même vu par quelqu'un d'autre.
func Check(secret, given string, at time.Time, used int64) (period int64, ok bool) {
	key, err := b32.DecodeString(secret)
	if err != nil || len(key) == 0 {
		return 0, false
	}
	now := step(at)
	for s := now - drift; s <= now+drift; s++ {
		if subtle.ConstantTimeCompare([]byte(code(key, s)), []byte(given)) == 1 && s > used {
			return s, true
		}
	}
	return 0, false
}

// URI est l'adresse à mettre dans le QR code.
func URI(secret, issuer, user string) string {
	issuer = strings.ReplaceAll(issuer, ":", " ") // sépare l'émetteur du compte
	q := url.Values{"secret": {secret}, "issuer": {issuer}}
	// Certaines applications affichent le « + » tel quel.
	return "otpauth://totp/" + url.PathEscape(issuer+":"+user) + "?" + strings.ReplaceAll(q.Encode(), "+", "%20")
}
