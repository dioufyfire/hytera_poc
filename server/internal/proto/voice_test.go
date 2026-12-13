package proto

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func TestChiffrement(t *testing.T) {
	c, err := NewCipher(bytes.Repeat([]byte{7}, KeySize))
	if err != nil {
		t.Fatal(err)
	}
	frame := Frame{Kind: KindVoice, Group: 3, Seq: 9, Opus: []byte("voix")}.Encode()
	packet := c.Seal(ToServer, 42, 1, frame)

	session, counter, ok := ParseHeader(packet)
	if !ok || session != 42 || counter != 1 {
		t.Fatalf("en-tête : %d %d %v", session, counter, ok)
	}
	plain, err := c.Open(ToServer, counter, packet)
	if err != nil || !bytes.Equal(plain, frame) {
		t.Fatalf("déchiffrement : %v", err)
	}
	if _, err := c.Open(ToDevice, counter, packet); err == nil {
		t.Error("un paquet renvoyé dans l'autre sens doit être refusé")
	}
	packet[2] ^= 1
	if _, err := c.Open(ToServer, counter, packet); err == nil {
		t.Error("un en-tête modifié doit être refusé")
	}
}

func TestRejeu(t *testing.T) {
	var r Replay
	steps := []struct {
		counter    uint64
		ok, newest bool
	}{
		{0, false, false}, {1, true, true}, {1, false, false}, {5, true, true},
		{3, true, false}, {3, false, false}, {200, true, true}, {100, false, false}, {137, true, false}, {136, false, false},
	}
	for _, s := range steps {
		if ok, newest := r.Accept(s.counter); ok != s.ok || newest != s.newest {
			t.Errorf("compteur %d : %v %v, attendu %v %v", s.counter, ok, newest, s.ok, s.newest)
		}
	}
}

func TestTrameInvalide(t *testing.T) {
	for _, n := range []int{0, frameHeader - 1, frameHeader + MaxOpus + 1} {
		if _, err := DecodeFrame(make([]byte, n)); err == nil {
			t.Errorf("une trame de %d octets doit être refusée", n)
		}
	}
}

// TestVecteurs fige le format : l'app Android vérifie les mêmes valeurs (VoiceProtocolTest.kt).
func TestVecteurs(t *testing.T) {
	key := make([]byte, KeySize)
	for i := range key {
		key[i] = byte(i)
	}
	c, err := NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	frame := Frame{Kind: KindVoice, Group: 0x0203, Speaker: 0x04050607, Seq: 8, Opus: []byte("voix")}.Encode()
	for _, v := range []struct {
		direction byte
		want      string
	}{
		{ToServer, "010000002a0000000000000001a9f90e59b009ea41234271456440bfa99baa77d984901303e28a7b5a316905"},
		{ToDevice, "010000002a000000000000000133ca26515abbb97ab4d1de94f93d5f506e7a5a330c3aa9b76d90176d068f14"},
	} {
		if got := hex.EncodeToString(c.Seal(v.direction, 42, 1, frame)); got != v.want {
			t.Errorf("sens %d : %s", v.direction, got)
		}
	}
}
