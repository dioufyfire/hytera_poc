// Package update publie une nouvelle version de l'application des radios et suit son installation.
//
// Une seule version est publiée à la fois, gardée dans un dossier du serveur. Android vérifie lui-même
// que l'APK est signé par la même clé que l'application installée : un serveur compromis ne peut pas
// installer autre chose que PoC Pro.
package update

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/proto"
	"github.com/dioufyfire/hytera_poc/server/internal/store"
)

const (
	Package = "com.tenezis.pocpro"
	MaxAPK  = 100 << 20
)

// Release est la version publiée.
type Release struct {
	Version int       `json:"version"` // versionCode d'Android, toujours croissant
	Name    string    `json:"name"`    // versionName, montré aux personnes
	Size    int       `json:"size"`
	SHA256  string    `json:"sha256"`
	Devices []string  `json:"devices"` // radios visées, vide : toutes
	At      time.Time `json:"at"`
	By      string    `json:"by"`
}

func (r *Release) targets(device string) bool {
	return len(r.Devices) == 0 || slices.Contains(r.Devices, device)
}

// Radio est ce que l'on sait de l'application d'une radio depuis sa dernière connexion.
type Radio struct {
	Device  string    `json:"device"`
	Version int       `json:"version"` // 0 : version trop ancienne pour le dire
	Name    string    `json:"name"`
	State   string    `json:"state"` // vide, ou le dernier état annoncé : download, install, failed
	Reason  string    `json:"reason,omitempty"`
	At      time.Time `json:"at"`
}

// Sender envoie un message à une radio connectée, voir hub.Hub.Send.
type Sender func(device string, m proto.Message)

type Center struct {
	dir  string
	log  *slog.Logger
	send Sender

	mu      sync.Mutex
	release *Release
	radios  map[string]*Radio
	online  map[string]int // connexions ouvertes : une radio qui se reconnecte en a deux un instant
}

// Open relit la version publiée. Le dossier est créé au besoin.
func Open(dir string, send Sender, log *slog.Logger) (*Center, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	c := &Center{dir: dir, log: log, send: send, radios: map[string]*Radio{}, online: map[string]int{}}
	raw, err := os.ReadFile(c.path("release.json"))
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err == nil {
		err = json.Unmarshal(raw, &c.release)
	}
	if err != nil {
		return nil, fmt.Errorf("%s : %w", c.path("release.json"), err)
	}
	return c, nil
}

func (c *Center) path(name string) string { return filepath.Join(c.dir, name) }

// APK donne le chemin du fichier publié, s'il concerne cette radio.
func (c *Center) APK(device string, version int) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.release == nil || c.release.Version != version || !c.release.targets(device) {
		return "", false
	}
	return c.path("app.apk"), true
}

// Publish vérifie l'APK, le garde et le propose aux radios visées qui sont connectées.
func (c *Center) Publish(apk []byte, devices []string, by string) (Release, error) {
	if len(apk) > MaxAPK {
		return Release{}, store.InvalidError("fichier trop gros")
	}
	m, err := ReadManifest(apk)
	if err != nil {
		return Release{}, store.InvalidError(err.Error())
	}
	if m.Package != Package {
		return Release{}, store.InvalidError(fmt.Sprintf("cette application est %s, pas PoC Pro", m.Package))
	}
	sum := sha256.Sum256(apk)
	r := Release{
		Version: m.VersionCode, Name: m.VersionName, Size: len(apk), SHA256: hex.EncodeToString(sum[:]),
		Devices: slices.Clone(devices), At: time.Now().UTC(), By: by,
	}
	if r.Devices == nil {
		r.Devices = []string{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := write(c.path("app.apk"), apk); err != nil {
		return Release{}, err
	}
	raw, _ := json.Marshal(r)
	if err := write(c.path("release.json"), raw); err != nil {
		return Release{}, err
	}
	c.release = &r
	for device := range c.online {
		if offer := c.offer(device); offer != nil {
			c.send(device, proto.Message{Type: proto.TypeUpdate, Update: offer})
		}
	}
	return r, nil
}

// Withdraw retire la version publiée : les radios qui ne l'ont pas encore ne la recevront pas.
func (c *Center) Withdraw() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, name := range []string{"release.json", "app.apk"} {
		if err := os.Remove(c.path(name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	c.release = nil
	return nil
}

func write(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Connected note la version d'une radio qui se connecte et renvoie la mise à jour à lui proposer.
func (c *Center) Connected(device string, version int, name string) *proto.Update {
	c.mu.Lock()
	defer c.mu.Unlock()
	r := c.radio(device)
	if r.Version != version && r.Version != 0 && version != 0 {
		c.log.Info("application mise à jour", "radio", device, "avant", r.Name, "après", name)
		r.State, r.Reason = "", ""
	}
	r.Version, r.Name, r.At = version, name, time.Now().UTC()
	c.online[device]++
	return c.offer(device)
}

func (c *Center) Disconnected(device string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.online[device]--; c.online[device] <= 0 {
		delete(c.online, device)
	}
}

// Report garde l'état d'installation annoncé par une radio.
func (c *Center) Report(device string, s proto.UpdateStatus) {
	c.mu.Lock()
	defer c.mu.Unlock()
	r := c.radio(device)
	r.State, r.Reason, r.At = s.State, s.Reason, time.Now().UTC()
	if s.State == "failed" {
		c.log.Warn("mise à jour refusée par la radio", "radio", device, "raison", s.Reason)
	}
}

func (c *Center) radio(device string) *Radio {
	r := c.radios[device]
	if r == nil {
		r = &Radio{Device: device}
		c.radios[device] = r
	}
	return r
}

// offer renvoie la version à installer, si la radio en a une plus ancienne. À appeler avec le verrou.
func (c *Center) offer(device string) *proto.Update {
	rel, r := c.release, c.radios[device]
	if rel == nil || r == nil || !rel.targets(device) || r.Version >= rel.Version {
		return nil
	}
	return &proto.Update{Version: rel.Version, Name: rel.Name, Size: rel.Size, SHA256: rel.SHA256}
}

// Status donne la version publiée et l'état de chaque radio connue depuis le démarrage du serveur.
func (c *Center) Status() (*Release, []Radio) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := []Radio{}
	for _, r := range c.radios {
		out = append(out, *r)
	}
	slices.SortFunc(out, func(a, b Radio) int { return cmpString(a.Device, b.Device) })
	if c.release == nil {
		return nil, out
	}
	rel := *c.release
	return &rel, out
}

func cmpString(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
