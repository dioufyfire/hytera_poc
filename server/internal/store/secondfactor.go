package store

import (
	"crypto/rand"
	"slices"
	"strings"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/totp"
)

const recoveryCodes = 10

// SecondFactor est la double authentification d'un compte. La clé doit rester lisible pour
// calculer les codes : elle est protégée par les droits du fichier, comme le reste.
type SecondFactor struct {
	Secret   string   `json:"secret"`
	Used     int64    `json:"used"`               // période du dernier code accepté, voir totp.Check
	Recovery []string `json:"recovery,omitempty"` // empreintes des codes de secours restants
}

// ErrCode : code faux, trop vieux ou déjà utilisé.
const ErrCode = InvalidError("code incorrect ou déjà utilisé, attendre le suivant")

// cleanCode accepte les codes recopiés avec des espaces, des tirets ou en minuscules.
func cleanCode(code string) string {
	return strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(code))
}

// EnableSecondFactor active la double authentification si code vient bien de secret,
// et renvoie les codes de secours, montrés une seule fois.
func (s *Store) EnableSecondFactor(user, secret, code string, now time.Time) (recovery []string, err error) {
	used, ok := totp.Check(secret, cleanCode(code), now, 0)
	if !ok {
		return nil, ErrCode
	}
	f := &SecondFactor{Secret: secret, Used: used}
	for range recoveryCodes {
		c := rand.Text()[:10] // 50 bits
		recovery = append(recovery, c[:5]+"-"+c[5:])
		f.Recovery = append(f.Recovery, hash(c))
	}
	return recovery, s.update(func(next *data) error {
		i := next.admin(user)
		if i < 0 {
			return ErrNotFound
		}
		if next.Admins[i].SecondFactor != nil {
			return InvalidError("la double authentification est déjà activée")
		}
		next.Admins[i].SecondFactor, next.Admins[i].SecondFactorAsked = f, true
		return nil
	})
}

// UseCode vérifie un code de l'application, ou un code de secours, et le consomme.
func (s *Store) UseCode(user, code string, now time.Time) (recovery bool, err error) {
	code = cleanCode(code)
	return recovery, s.update(func(next *data) error {
		i := next.admin(user)
		if i < 0 || next.Admins[i].SecondFactor == nil {
			return ErrCode
		}
		f := *next.Admins[i].SecondFactor // copie : l'original est peut-être en cours de lecture
		if used, ok := totp.Check(f.Secret, code, now, f.Used); ok {
			f.Used = used
		} else if j := slices.Index(f.Recovery, hash(code)); j >= 0 {
			f.Recovery = slices.Delete(slices.Clone(f.Recovery), j, j+1)
			recovery = true
		} else {
			return ErrCode
		}
		next.Admins[i].SecondFactor = &f
		return nil
	})
}

// DisableSecondFactor retire la double authentification. Avec ask, elle sera proposée de nouveau à la connexion.
func (s *Store) DisableSecondFactor(user string, ask bool) error {
	return s.update(func(next *data) error {
		i := next.admin(user)
		if i < 0 {
			return ErrNotFound
		}
		next.Admins[i].SecondFactor, next.Admins[i].SecondFactorAsked = nil, !ask
		return nil
	})
}

// SkipSecondFactor retient que le compte a répondu « plus tard » à la proposition.
func (s *Store) SkipSecondFactor(user string) error {
	return s.update(func(next *data) error {
		i := next.admin(user)
		if i < 0 {
			return ErrNotFound
		}
		next.Admins[i].SecondFactorAsked = true
		return nil
	})
}
