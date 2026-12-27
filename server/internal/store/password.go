package store

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"unicode/utf8"
)

const (
	MinPassword = 12
	maxPassword = 200
	iterations  = 600_000 // recommandation OWASP pour PBKDF2-SHA256
)

// decoy est vérifié quand l'utilisateur n'existe pas : la réponse met alors le même temps,
// ce qui ne révèle pas quels noms existent.
var decoy = derive("", make([]byte, 16), iterations)

func derive(password string, salt []byte, rounds int) string {
	key, err := pbkdf2.Key(sha256.New, password, salt, rounds, 32)
	if err != nil {
		panic(err) // impossible : les paramètres sont fixes
	}
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("pbkdf2-sha256 %d %s %s", rounds, b64.EncodeToString(salt), b64.EncodeToString(key))
}

func matches(password, stored string) bool {
	var rounds int
	var salt64, key string
	if _, err := fmt.Sscanf(stored, "pbkdf2-sha256 %d %s %s", &rounds, &salt64, &key); err != nil {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(salt64)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(derive(password, salt, rounds)), []byte(stored)) == 1
}

// newPassword dérive un mot de passe avec un sel neuf.
func newPassword(password string) string {
	salt := make([]byte, 16)
	rand.Read(salt) // ne renvoie jamais d'erreur
	return derive(password, salt, iterations)
}

func checkPassword(password string) error {
	if n := utf8.RuneCountInString(password); n < MinPassword || n > maxPassword {
		return InvalidError(fmt.Sprintf("le mot de passe doit avoir entre %d et %d caractères", MinPassword, maxPassword))
	}
	return nil
}

// SetAdmin crée un administrateur. Si le compte existe, il reçoit ce mot de passe, devient administrateur
// et perd sa double authentification : c'est le dépannage de qui a tout perdu.
func (s *Store) SetAdmin(user, password string) error {
	user, err := cleanName(user, maxDeviceLabel)
	if err != nil {
		return err
	}
	if err := checkPassword(password); err != nil {
		return err
	}
	a := Admin{User: user, Password: newPassword(password)}
	return s.update(func(next *data) error {
		if i := next.admin(user); i >= 0 {
			next.Admins[i] = a
		} else {
			next.Admins = append(next.Admins, a)
		}
		return nil
	})
}

// SetPassword change le mot de passe d'un compte, sans toucher à ses droits.
func (s *Store) SetPassword(user, password string) error {
	if err := checkPassword(password); err != nil {
		return err
	}
	derived := newPassword(password)
	return s.update(func(next *data) error {
		i := next.admin(user)
		if i < 0 {
			return ErrNotFound
		}
		next.Admins[i].Password = derived
		return nil
	})
}

// CheckAdmin est volontairement lent, pour freiner les essais de mots de passe.
func (s *Store) CheckAdmin(user, password string) bool {
	if len(password) > 4*maxPassword {
		return false
	}
	for _, a := range s.read().Admins {
		if a.User == user {
			return matches(password, a.Password)
		}
	}
	matches(password, decoy)
	return false
}

func (s *Store) HasAdmin() bool { return len(s.read().Admins) > 0 }
