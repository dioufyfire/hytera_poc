package store

import (
	"crypto/rand"
	"slices"
	"strings"
)

// User est un compte de la console, sans son mot de passe.
type User struct {
	User     string `json:"user"`
	Operator bool   `json:"operator"` // sinon administrateur

	SecondFactor bool `json:"second_factor"` // double authentification active ; ignoré à la création et à la modification
	AskSecond    bool `json:"-"`             // jamais proposée à ce compte
	Recovery     int  `json:"-"`             // codes de secours restants
}

func (a Admin) user() User {
	u := User{User: a.User, Operator: a.Operator, AskSecond: !a.SecondFactorAsked}
	if a.SecondFactor != nil {
		u.SecondFactor, u.Recovery = true, len(a.SecondFactor.Recovery)
	}
	return u
}

func (s *Store) Users() []User {
	out := []User{}
	for _, a := range s.read().Admins {
		out = append(out, a.user())
	}
	return out
}

// User donne les droits actuels d'un compte ; ok est faux s'il n'existe plus.
func (s *Store) User(name string) (u User, ok bool) {
	d := s.read()
	i := d.admin(name)
	if i < 0 {
		return u, false
	}
	return d.Admins[i].user(), true
}

func (d *data) admin(user string) int {
	return slices.IndexFunc(d.Admins, func(a Admin) bool { return a.User == user })
}

// keepAdmin refuse une modification qui ne laisserait aucun administrateur.
func (d *data) keepAdmin() error {
	if !slices.ContainsFunc(d.Admins, func(a Admin) bool { return !a.Operator }) {
		return InvalidError("il faut garder au moins un administrateur")
	}
	return nil
}

// AddUser crée un compte et renvoie son mot de passe, montré une seule fois.
func (s *Store) AddUser(u User) (password string, err error) {
	if u.User, err = cleanName(u.User, maxDeviceLabel); err != nil {
		return "", err
	}
	password = rand.Text()
	a := Admin{User: u.User, Password: newPassword(password), Operator: u.Operator}
	return password, s.update(func(next *data) error {
		if slices.ContainsFunc(next.Admins, func(o Admin) bool { return strings.EqualFold(o.User, a.User) }) {
			return InvalidError("un compte porte déjà ce nom")
		}
		next.Admins = append(next.Admins, a)
		return nil
	})
}

// ResetPassword donne un nouveau mot de passe à un compte.
func (s *Store) ResetPassword(user string) (password string, err error) {
	password = rand.Text()
	return password, s.SetPassword(user, password)
}

// SetOperator change les droits d'un compte.
func (s *Store) SetOperator(user string, operator bool) error {
	return s.update(func(next *data) error {
		i := next.admin(user)
		if i < 0 {
			return ErrNotFound
		}
		next.Admins[i].Operator = operator
		return next.keepAdmin()
	})
}

func (s *Store) RemoveUser(user string) error {
	return s.update(func(next *data) error {
		i := next.admin(user)
		if i < 0 {
			return ErrNotFound
		}
		next.Admins = slices.Delete(next.Admins, i, i+1)
		return next.keepAdmin()
	})
}
