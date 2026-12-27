package totp

import (
	"testing"
	"time"
)

// Exemples de la RFC 6238, annexe B, réduits à six chiffres. La clé est « 12345678901234567890 ».
const rfcSecret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"

func TestExemplesDeLaRFC(t *testing.T) {
	for at, want := range map[int64]string{
		59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037", 20000000000: "353130",
	} {
		if got, err := Code(rfcSecret, time.Unix(at, 0)); err != nil || got != want {
			t.Errorf("à %d : %q %v, attendu %q", at, got, err, want)
		}
	}
}

func TestVerification(t *testing.T) {
	now := time.Unix(1234567890, 0)
	at := func(shift time.Duration) string {
		c, _ := Code(rfcSecret, now.Add(shift))
		return c
	}
	for shift, want := range map[time.Duration]bool{0: true, -30 * time.Second: true, 30 * time.Second: true, -60 * time.Second: false, 60 * time.Second: false} {
		if _, ok := Check(rfcSecret, at(shift), now, 0); ok != want {
			t.Errorf("décalage %v : %v", shift, ok)
		}
	}
	used, _ := Check(rfcSecret, at(0), now, 0)
	if _, ok := Check(rfcSecret, at(0), now, used); ok {
		t.Error("un code ne doit servir qu'une fois")
	}
	if _, ok := Check(rfcSecret, at(-30*time.Second), now, used); ok {
		t.Error("un code plus ancien que le dernier accepté doit être refusé")
	}
	if _, ok := Check("", "000000", now, 0); ok {
		t.Error("sans clé, aucun code n'est bon")
	}
}

func TestAdresseDuQRCode(t *testing.T) {
	want := "otpauth://totp/S%C3%A9curit%C3%A9%20Plus:Awa%20Diop?issuer=S%C3%A9curit%C3%A9%20Plus&secret=ABC"
	if got := URI("ABC", "Sécurité Plus", "Awa Diop"); got != want {
		t.Errorf("%s, attendu %s", got, want)
	}
}
