// Package store garde les groupes, les radios et les comptes de la console dans un fichier JSON.
//
// Tout tient en mémoire et chaque modification réécrit le fichier : c'est suffisant pour
// quelques milliers de radios. PostgreSQL viendra avec l'historique, les messages et le GPS.
package store

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
)

// Erreurs dont le texte peut être montré à un administrateur.
var (
	ErrNotFound = errors.New("élément introuvable")
	ErrExists   = errors.New("cette radio existe déjà")
)

// InvalidError signale une valeur refusée.
type InvalidError string

func (e InvalidError) Error() string { return string(e) }

const (
	maxDeviceLabel = 40
	maxGroupName   = 30
	MaxPriority    = 10
	MaxGroup       = 0x7fff // au-delà : appels privés
	MinLoneWorker  = 5
	MaxLoneWorker  = 480
)

var deviceID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

type Group struct {
	ID   uint16 `json:"id"`
	Name string `json:"name"`
}

type Device struct {
	ID        string   `json:"id"`         // numéro de série
	Label     string   `json:"label"`      // nom affiché
	TokenHash string   `json:"token_hash"` // SHA-256 du jeton : le jeton lui-même n'est pas gardé
	Priority  int      `json:"priority"`   // plus grand = plus prioritaire
	Groups    []uint16 `json:"groups"`
	Disabled  bool     `json:"disabled,omitempty"`

	NoLocation bool `json:"no_location,omitempty"` // position jamais demandée, même pendant un SOS
	LoneWorker int  `json:"lone_worker,omitempty"` // travailleur isolé : minutes entre deux appuis demandés, 0 : non

	Usage string `json:"usage,omitempty"` // icône sur la carte de la console, vide : agent à pied

	// Affectation, voir staff.go : un employé, un emplacement fixe, ou aucun des deux.
	Employee int    `json:"employee,omitempty"`
	Place    *Place `json:"place,omitempty"` // jamais modifié sur place
}

// usages sont les icônes connues de la console, voir Usage.tsx. L'agent à pied est gardé vide.
var usages = []string{"", "car", "moto", "truck", "bus", "boat", "post"}

type Admin struct {
	User     string `json:"user"`
	Password string `json:"password"`           // dérivé, voir password.go
	Operator bool   `json:"operator,omitempty"` // droits réduits, voir user.go

	SecondFactor      *SecondFactor `json:"second_factor,omitempty"`       // nil : mot de passe seul ; jamais modifié sur place
	SecondFactorAsked bool          `json:"second_factor_asked,omitempty"` // déjà proposée à ce compte
}

// data est le contenu du fichier.
type data struct {
	Groups    []Group    `json:"groups"`
	Devices   []Device   `json:"devices"`
	Admins    []Admin    `json:"admins,omitempty"`
	Alarms    []Alarm    `json:"alarms,omitempty"`    // de la plus ancienne à la plus récente
	Console   *Console   `json:"console,omitempty"`   // nil : réglages par défaut
	Recording *Recording `json:"recording,omitempty"` // de même
	Brand     *Brand     `json:"brand,omitempty"`     // de même
	Logo      *logo      `json:"logo,omitempty"`
	Rules     *Rules     `json:"rules,omitempty"` // alertes automatiques ; nil : par défaut
	Zones     []Zone     `json:"zones,omitempty"`
	POIs      []POI      `json:"pois,omitempty"`   // points d'intérêt
	Nearby    *Nearby    `json:"nearby,omitempty"` // localisation sans GPS ; nil : par défaut

	Employees []Employee `json:"employees,omitempty"`
	Holders   []Holder   `json:"holders,omitempty"` // qui avait quelle radio, dans l'ordre
}

// Store peut être utilisé par plusieurs goroutines.
type Store struct {
	path string
	lock *os.File

	mu   sync.RWMutex
	data data // remplacé en entier à chaque modification, jamais modifié sur place
}

// Open charge le fichier et le réserve : un seul programme peut l'utiliser à la fois.
// Sans cela, une commande lancée pendant que le serveur tourne serait effacée par lui.
func Open(path string) (*Store, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		return nil, fmt.Errorf("%s est déjà utilisé, sans doute par le serveur : passer par la console ou arrêter le serveur", path)
	}
	// Relu une fois réservé, au cas où il aurait changé entre-temps.
	if raw, err = os.ReadFile(path); err != nil {
		lock.Close()
		return nil, err
	}
	s := &Store{path: path, lock: lock}
	if err = json.Unmarshal(raw, &s.data); err == nil {
		err = s.data.check()
	}
	if err != nil {
		lock.Close()
		return nil, fmt.Errorf("%s : %w", path, err)
	}
	return s, nil
}

// Close libère le fichier.
func (s *Store) Close() error { return s.lock.Close() }

// Create prépare un fichier neuf avec un premier groupe. Échoue si le fichier existe.
func Create(path, group string) error {
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s existe déjà", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return data{Groups: []Group{{ID: 1, Name: group}}, Devices: []Device{}}.save(path)
}

func (d data) check() error {
	ids := map[uint16]bool{}
	for _, g := range d.Groups {
		if g.ID == 0 || ids[g.ID] {
			return fmt.Errorf("groupe %d : identifiant nul ou en double", g.ID)
		}
		ids[g.ID] = true
	}
	seen := map[string]bool{}
	for _, v := range d.Devices {
		if v.ID == "" || seen[v.ID] {
			return fmt.Errorf("radio %q : identifiant vide ou en double", v.ID)
		}
		seen[v.ID] = true
		for _, g := range v.Groups {
			if !ids[g] {
				return InvalidError(fmt.Sprintf("groupe %d inconnu", g))
			}
		}
	}
	return nil
}

// update applique une modification : soit elle est vérifiée et enregistrée en entier, soit rien ne change.
// change peut modifier les listes, qui sont des copies, mais pas les groupes d'une radio sur place.
func (s *Store) update(change func(*data) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := data{
		slices.Clone(s.data.Groups), slices.Clone(s.data.Devices), slices.Clone(s.data.Admins), slices.Clone(s.data.Alarms),
		s.data.Console, s.data.Recording, s.data.Brand, s.data.Logo, s.data.Rules, slices.Clone(s.data.Zones), slices.Clone(s.data.POIs), s.data.Nearby,
		slices.Clone(s.data.Employees), slices.Clone(s.data.Holders),
	}
	if err := change(&next); err != nil {
		return err
	}
	if err := next.check(); err != nil {
		return err
	}
	if err := next.save(s.path); err != nil {
		return err
	}
	s.data = next
	return nil
}

func (s *Store) read() data {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data
}

// Groups et Devices renvoient des listes à ne pas modifier.
func (s *Store) Groups() []Group   { return s.read().Groups }
func (s *Store) Devices() []Device { return s.read().Devices }

// --- Radios ---

func (d *data) device(id string) int {
	return slices.IndexFunc(d.Devices, func(o Device) bool { return o.ID == id })
}

func (d *Device) clean() error {
	if !deviceID.MatchString(d.ID) {
		return InvalidError("numéro de série invalide : lettres, chiffres, tirets, 64 caractères au plus")
	}
	if d.Priority < 0 || d.Priority > MaxPriority {
		return InvalidError(fmt.Sprintf("la priorité va de 0 à %d", MaxPriority))
	}
	if d.LoneWorker != 0 && (d.LoneWorker < MinLoneWorker || d.LoneWorker > MaxLoneWorker) {
		return InvalidError(fmt.Sprintf("travailleur isolé : de %d à %d minutes", MinLoneWorker, MaxLoneWorker))
	}
	if !slices.Contains(usages, d.Usage) {
		return InvalidError("usage de la radio inconnu")
	}
	d.Groups = slices.Compact(slices.Sorted(slices.Values(d.Groups)))
	if d.Groups == nil {
		d.Groups = []uint16{}
	}
	var err error
	d.Label, err = cleanName(d.Label, maxDeviceLabel)
	return err
}

// AddDevice ajoute une radio et renvoie son jeton, montré une seule fois.
func (s *Store) AddDevice(d Device) (token string, err error) {
	if err := d.clean(); err != nil {
		return "", err
	}
	token = rand.Text()
	d.TokenHash = hash(token)
	d.Employee, d.Place = 0, nil // voir Assign
	return token, s.update(func(next *data) error {
		if next.device(d.ID) >= 0 {
			return ErrExists
		}
		next.Devices = append(next.Devices, d)
		return nil
	})
}

// SetDevice change les réglages d'une radio, sans toucher à son jeton ni à son affectation.
func (s *Store) SetDevice(d Device) error {
	if err := d.clean(); err != nil {
		return err
	}
	return s.update(func(next *data) error {
		i := next.device(d.ID)
		if i < 0 {
			return ErrNotFound
		}
		old := next.Devices[i]
		d.TokenHash, d.Employee, d.Place = old.TokenHash, old.Employee, old.Place
		next.Devices[i] = d
		return nil
	})
}

// RenewToken donne un nouveau jeton à une radio : l'ancien ne marche plus.
func (s *Store) RenewToken(id string) (token string, err error) {
	token = rand.Text()
	return token, s.update(func(next *data) error {
		i := next.device(id)
		if i < 0 {
			return ErrNotFound
		}
		next.Devices[i].TokenHash = hash(token)
		return nil
	})
}

func (s *Store) RemoveDevice(id string) error {
	return s.update(func(next *data) error {
		i := next.device(id)
		if i < 0 {
			return ErrNotFound
		}
		next.assign(i, 0, nil, time.Now())
		next.Devices = slices.Delete(next.Devices, i, i+1)
		return nil
	})
}

// Settings est ce qu'une radio reçoit à la connexion.
type Settings struct {
	Device Device
	Groups []Group
}

// Authenticate renvoie les réglages de la radio si elle est connue, active et présente le bon jeton.
func (s *Store) Authenticate(id, token string) (Settings, bool) {
	out, ok := s.Settings(id)
	good := subtle.ConstantTimeCompare([]byte(hash(token)), []byte(out.Device.TokenHash)) == 1
	if !ok || !good {
		return Settings{}, false
	}
	return out, true
}

// Settings renvoie les réglages actuels d'une radio ; ok est faux si elle n'existe pas ou est désactivée.
func (s *Store) Settings(id string) (out Settings, ok bool) {
	d := s.read()
	i := d.device(id)
	if i < 0 || d.Devices[i].Disabled {
		return out, false
	}
	out.Device = d.Devices[i]
	for _, g := range d.Groups {
		if slices.Contains(out.Device.Groups, g.ID) {
			out.Groups = append(out.Groups, g)
		}
	}
	return out, true
}

// Equal dit si la radio peut garder ses réglages. L'usage et l'affectation ne servent qu'à la console : les changer ne la reconnecte pas.
func (s Settings) Equal(o Settings) bool {
	s.Device.Usage, o.Device.Usage = "", ""
	s.Device.Employee, o.Device.Employee = 0, 0
	s.Device.Place, o.Device.Place = nil, nil
	return reflect.DeepEqual(s, o)
}

// --- Groupes ---

func (d *data) group(id uint16) int {
	return slices.IndexFunc(d.Groups, func(g Group) bool { return g.ID == id })
}

func (d *data) checkName(g Group) error {
	for _, o := range d.Groups {
		if o.ID != g.ID && strings.EqualFold(o.Name, g.Name) {
			return InvalidError("un groupe porte déjà ce nom")
		}
	}
	return nil
}

func (s *Store) AddGroup(name string) (Group, error) {
	name, err := cleanName(name, maxGroupName)
	if err != nil {
		return Group{}, err
	}
	g := Group{Name: name}
	err = s.update(func(next *data) error {
		last := uint16(0)
		for _, o := range next.Groups {
			last = max(last, o.ID)
		}
		if last == MaxGroup {
			return InvalidError("plus aucun numéro de groupe disponible")
		}
		g.ID = last + 1
		next.Groups = append(next.Groups, g)
		return next.checkName(g)
	})
	return g, err
}

func (s *Store) RenameGroup(id uint16, name string) error {
	name, err := cleanName(name, maxGroupName)
	if err != nil {
		return err
	}
	return s.update(func(next *data) error {
		i := next.group(id)
		if i < 0 {
			return ErrNotFound
		}
		next.Groups[i].Name = name
		return next.checkName(next.Groups[i])
	})
}

// RemoveGroup supprime un groupe et le retire de toutes les radios.
func (s *Store) RemoveGroup(id uint16) error {
	return s.update(func(next *data) error {
		i := next.group(id)
		if i < 0 {
			return ErrNotFound
		}
		next.Groups = slices.Delete(next.Groups, i, i+1)
		for j := range next.Devices {
			d := &next.Devices[j]
			d.Groups = slices.DeleteFunc(slices.Clone(d.Groups), func(g uint16) bool { return g == id })
		}
		for j := range next.Zones { // une zone sans groupe ne surveille plus personne, sans être effacée
			z := &next.Zones[j]
			z.Groups = slices.DeleteFunc(slices.Clone(z.Groups), func(g uint16) bool { return g == id })
		}
		return nil
	})
}

func cleanName(name string, limit int) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", InvalidError("le nom est vide")
	}
	if utf8.RuneCountInString(name) > limit {
		return "", InvalidError(fmt.Sprintf("le nom dépasse %d caractères", limit))
	}
	if strings.ContainsFunc(name, unicode.IsControl) {
		return "", InvalidError("le nom contient un caractère interdit")
	}
	return name, nil
}

// save écrit à côté puis renomme : le fichier n'est jamais à moitié écrit.
func (d data) save(path string) error {
	raw, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".ptt-*") // droits 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(append(raw, '\n'))
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func hash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
