// Package history garde la trace des prises de parole et des appels privés, avec leur enregistrement.
//
// Chaque jour a son dossier : un index avec une ligne JSON par élément, et un fichier Ogg Opus par prise
// de parole, chiffré (voir crypt.go). Effacer les jours trop anciens suffit donc à respecter la durée de conservation.
package history

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/hub"
	"github.com/dioufyfire/hytera_poc/server/internal/proto"
	"github.com/dioufyfire/hytera_poc/server/internal/store"
)

const (
	dayFormat = "2006-01-02"
	indexName = "index.jsonl"
	queueSize = 8192 // événements en attente d'écriture
	maxGap    = 16   // trames perdues comblées d'un coup, environ une seconde
	maxFrames = 6000 // par prise de parole ; le hub la coupe bien avant
)

// Entry est une prise de parole (Call faux) ou un appel privé terminé (Call vrai).
type Entry struct {
	ID       int64      `json:"id"`             // heure de début en millisecondes depuis 1970, unique
	Talk     uint64     `json:"talk,omitempty"` // numéro de la prise de parole donné par le hub, croissant
	From     hub.Party  `json:"from"`
	Group    uint16     `json:"group,omitempty"`
	To       *hub.Party `json:"to,omitempty"` // appel privé
	Ms       int64      `json:"ms"`           // durée
	Audio    bool       `json:"audio,omitempty"`
	Call     bool       `json:"call,omitempty"`
	Answered bool       `json:"answered,omitempty"` // appel : la personne appelée a parlé
}

// event est une étape à traiter dans l'ordre par la goroutine d'écriture.
type event func()

type recording struct {
	entry   Entry
	packets [][]byte
	next    uint32 // numéro de trame attendu
	keep    bool   // garder le son
}

// Recorder implémente hub.Recorder : il met tout en file et écrit à part, sans jamais ralentir la voix.
type Recorder struct {
	dir   string
	store *store.Store
	keys  *keyring
	log   *slog.Logger

	queue    chan event
	done     chan struct{}
	stop     chan struct{} // arrête le chiffrement des anciens fichiers
	sealed   chan struct{} // fermé quand il est fini
	dropped  atomic.Int64
	revision atomic.Int64

	// Utilisés seulement par la goroutine d'écriture.
	active map[uint64]*recording
	last   int64
}

var _ hub.Recorder = (*Recorder)(nil)

// Open ouvre l'historique du dossier dir. keyFile contient la clé des enregistrements, créée si besoin :
// le garder hors de dir, sinon une copie du dossier suffit à tout écouter.
func Open(dir, keyFile string, st *store.Store, log *slog.Logger) (*Recorder, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	keys, err := openKeyring(keyFile)
	if err != nil {
		return nil, err
	}
	if keys.created {
		log.Warn("clé des enregistrements créée : en garder une copie hors du serveur", "fichier", keyFile)
	}
	r := &Recorder{
		dir: dir, store: st, keys: keys, log: log, queue: make(chan event, queueSize), done: make(chan struct{}),
		stop: make(chan struct{}), sealed: make(chan struct{}),
		active: map[uint64]*recording{},
	}
	go r.run()
	go r.sealOld()
	return r, nil
}

// sealOld chiffre les enregistrements d'avant le chiffrement, à part pour ne pas retarder les nouveaux.
// Interrompu, il reprend au démarrage suivant.
func (r *Recorder) sealOld() {
	defer close(r.sealed)
	files, err := filepath.Glob(filepath.Join(r.dir, "????-??-??", "*.ogg"))
	if err != nil {
		r.log.Error("anciens enregistrements non chiffrés", "err", err)
		return
	}
	done, failed, unknown := 0, 0, 0
	for _, path := range files {
		select {
		case <-r.stop:
			return
		default:
		}
		id, err := strconv.ParseInt(strings.TrimSuffix(filepath.Base(path), ".ogg"), 10, 64)
		if err != nil {
			continue
		}
		clear, known, err := r.sealFile(path, id)
		switch {
		case errors.Is(err, os.ErrNotExist): // effacé entre-temps, trop ancien
		case err != nil:
			failed++
			r.log.Error("ancien enregistrement non chiffré", "id", id, "err", err)
		case clear:
			done++
		case !known:
			unknown++
		}
	}
	if done > 0 || failed > 0 {
		r.log.Info("anciens enregistrements chiffrés", "nombre", done, "erreurs", failed)
	}
	if unknown > 0 {
		r.log.Error("enregistrements illisibles : leur clé manque dans le fichier de clés", "nombre", unknown)
	}
}

// sealFile chiffre un fichier en clair. L'original n'est remplacé qu'après relecture du résultat.
// known est faux si le fichier est déjà chiffré avec une clé absente.
func (r *Recorder) sealFile(path string, id int64) (clear, known bool, err error) {
	f, err := os.Open(path)
	if err != nil {
		return false, true, err
	}
	defer f.Close()
	head := make([]byte, headerSize)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && err != io.EOF {
		return false, true, err
	}
	if !isClear(head[:n]) {
		complete := n == headerSize && isSealed(head)
		return false, !complete || r.keys.keys[keyID(head[len(sealedMagic):])] != nil, nil
	}
	sound, err := os.ReadFile(path)
	if err != nil {
		return true, true, err
	}
	data := r.keys.seal(id, sound)
	if back, err := r.keys.open(id, data); err != nil || !bytes.Equal(back, sound) {
		return true, true, fmt.Errorf("relecture : %w", ErrUnreadable)
	}
	return true, true, replaceFile(path, data)
}

func (r *Recorder) run() {
	defer close(r.done)
	r.purge()
	clean := time.NewTicker(time.Hour)
	defer clean.Stop()
	for {
		select {
		case e := <-r.queue:
			if e == nil {
				for id := range r.active {
					r.finish(id)
				}
				return
			}
			e()
		case <-clean.C:
			r.purge()
		}
		if n := r.dropped.Swap(0); n > 0 {
			r.log.Error("historique incomplet, disque trop lent", "evenements perdus", n)
		}
	}
}

// Close écrit ce qui reste en attente, y compris les prises de parole en cours.
func (r *Recorder) Close() {
	close(r.stop)
	r.queue <- nil
	<-r.done
	<-r.sealed
}

func (r *Recorder) push(e event) {
	select {
	case r.queue <- e:
	default:
		r.dropped.Add(1)
	}
}

func (r *Recorder) TalkStarted(t hub.Talk) {
	at := time.Now()
	r.push(func() {
		rules := r.store.Recording()
		r.active[t.ID] = &recording{
			entry: Entry{ID: r.id(at), Talk: t.ID, From: t.From, Group: t.Group, To: t.To},
			keep:  rules.Groups && t.To == nil || rules.Private && t.To != nil,
		}
	})
}

func (r *Recorder) TalkFrame(talk uint64, f proto.Frame) {
	r.push(func() {
		rec := r.active[talk]
		count, d := frames(f.Opus)
		if rec == nil || count == 0 || len(rec.packets) >= maxFrames {
			return
		}
		if len(rec.packets) > 0 {
			if f.Seq < rec.next {
				return // arrivée trop tard, son trou est déjà comblé
			}
			for range min(f.Seq-rec.next, maxGap) {
				rec.packets = append(rec.packets, lost(f.Opus))
				rec.entry.Ms += d.Milliseconds()
			}
		}
		rec.next = f.Seq + 1
		rec.packets = append(rec.packets, f.Opus)
		rec.entry.Ms += d.Milliseconds()
	})
}

func (r *Recorder) TalkEnded(talk uint64) { r.push(func() { r.finish(talk) }) }

func (r *Recorder) CallEnded(c hub.Call) {
	r.push(func() {
		r.write(Entry{
			ID: r.id(c.Start), From: c.From, To: &c.To, Ms: c.Duration.Milliseconds(), Call: true, Answered: c.Answered,
		}, nil)
	})
}

// id donne un numéro unique proche de l'heure donnée.
func (r *Recorder) id(at time.Time) int64 {
	id := at.UnixMilli()
	if id <= r.last && id > r.last-1000 { // plusieurs groupes dans la même milliseconde
		id = r.last + 1
	}
	r.last = max(r.last, id)
	return id
}

func (r *Recorder) finish(talk uint64) {
	rec := r.active[talk]
	delete(r.active, talk)
	if rec == nil || len(rec.packets) == 0 { // PTT appuyé sans parler
		return
	}
	var sound []byte
	if rec.keep {
		sound = encodeOgg(uint32(rec.entry.ID), rec.packets)
	}
	r.write(rec.entry, sound)
}

func (r *Recorder) write(e Entry, sound []byte) {
	dir := r.day(e.ID)
	err := os.MkdirAll(dir, 0o700)
	if err == nil && sound != nil {
		// Écrit avant l'index : une ligne annonce toujours un fichier complet.
		if err := os.WriteFile(r.file(e.ID), r.keys.seal(e.ID, sound), 0o600); err != nil {
			os.Remove(r.file(e.ID))
			r.log.Error("voix non enregistrée", "err", err)
		} else {
			e.Audio = true
		}
	}
	var f *os.File
	if err == nil {
		f, err = os.OpenFile(filepath.Join(dir, indexName), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	}
	if err == nil {
		line, _ := json.Marshal(e) // ne contient que des types simples
		_, err = f.Write(append(line, '\n'))
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
	}
	if err != nil {
		r.log.Error("historique non enregistré", "err", err)
		return
	}
	r.revision.Add(1)
}

func (r *Recorder) day(id int64) string {
	return filepath.Join(r.dir, time.UnixMilli(id).UTC().Format(dayFormat))
}

func (r *Recorder) file(id int64) string { return filepath.Join(r.day(id), fmt.Sprintf("%d.ogg", id)) }

// Audio donne un enregistrement déchiffré, en Ogg Opus. L'erreur est os.ErrNotExist s'il n'existe pas
// ou plus, ErrUnreadable s'il ne peut pas être déchiffré.
func (r *Recorder) Audio(id int64) ([]byte, error) {
	data, err := os.ReadFile(r.file(id))
	if err != nil {
		return nil, err
	}
	return r.keys.open(id, data)
}

// Revision change à chaque nouvel élément.
func (r *Recorder) Revision() int64 { return r.revision.Load() }

// Purge efface maintenant les jours trop anciens, après un changement de durée.
func (r *Recorder) Purge() { r.push(r.purge) }

func (r *Recorder) purge() {
	limit := time.Now().UTC().AddDate(0, 0, -r.store.Recording().Days).Format(dayFormat)
	days, err := r.days()
	if err != nil {
		r.log.Error("historique illisible", "err", err)
	}
	for _, day := range days {
		if day >= limit {
			continue
		}
		if err := os.RemoveAll(filepath.Join(r.dir, day)); err != nil {
			r.log.Error("historique non effacé", "jour", day, "err", err)
			continue
		}
		r.log.Info("historique effacé", "jour", day)
		r.revision.Add(1)
	}
}

// days liste les jours enregistrés, du plus ancien au plus récent, sans les autres fichiers du dossier.
func (r *Recorder) days() ([]string, error) {
	entries, err := os.ReadDir(r.dir)
	var out []string
	for _, e := range entries {
		if _, err := time.Parse(dayFormat, e.Name()); err == nil && e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out, err
}

// Filter choisit les éléments à lire. Un champ nul ou vide ne filtre pas.
type Filter struct {
	Before int64  // numéro exclu : heure en millisecondes
	Group  uint16 // prises de parole de ce groupe
	Device string // radio qui parle ou participe à l'appel
	Limit  int
}

func (f Filter) match(e Entry) bool {
	return (f.Before == 0 || e.ID < f.Before) && (f.Group == 0 || e.Group == f.Group) &&
		(f.Device == "" || e.From.Device == f.Device || e.To != nil && e.To.Device == f.Device)
}

// List renvoie les éléments demandés, du plus récent au plus ancien.
func (r *Recorder) List(f Filter) ([]Entry, error) {
	days, err := r.days()
	if err != nil {
		return nil, err
	}
	out := []Entry{}
	for _, day := range slices.Backward(days) {
		if f.Before != 0 && day > time.UnixMilli(f.Before).UTC().Format(dayFormat) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(r.dir, day, indexName))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var found []Entry
		lines := bufio.NewScanner(bytes.NewReader(raw))
		for lines.Scan() {
			var e Entry
			if json.Unmarshal(lines.Bytes(), &e) == nil && f.match(e) { // une ligne abîmée est ignorée
				found = append(found, e)
			}
		}
		// Écrits à la fin de chaque prise de parole, donc pas toujours dans l'ordre du début.
		slices.SortFunc(found, func(a, b Entry) int { return int(b.ID - a.ID) })
		if out = append(out, found...); len(out) >= f.Limit {
			return out[:f.Limit], nil
		}
	}
	return out, nil
}

// Missed renvoie les dernières prises de parole du groupe après le numéro after, de moins de maxAge,
// sauf celles de la radio except : ce qu'une radio a pu manquer pendant une coupure. Du plus ancien au plus récent.
func (r *Recorder) Missed(group uint16, after uint64, except string, maxAge time.Duration, limit int) ([]Entry, error) {
	since := time.Now().Add(-maxAge).UnixMilli()
	found, err := r.List(Filter{Group: group, Limit: 100})
	if err != nil {
		return nil, err
	}
	out := []Entry{}
	for _, e := range found { // du plus récent au plus ancien
		if e.ID < since || e.Talk <= after || len(out) == limit {
			break
		}
		if !e.Call && e.To == nil && e.From.Device != except {
			out = append(out, e)
		}
	}
	slices.Reverse(out)
	return out, nil
}

// Packets renvoie le groupe et les paquets Opus enregistrés d'une prise de parole récente, retrouvée par son numéro.
func (r *Recorder) Packets(talk uint64) (uint16, [][]byte, bool) {
	found, err := r.List(Filter{Limit: 500})
	if err != nil {
		return 0, nil, false
	}
	for _, e := range found {
		if e.Talk == talk && e.Audio && e.To == nil {
			data, err := r.Audio(e.ID)
			if err != nil {
				r.log.Error("enregistrement non relu", "id", e.ID, "err", err)
				return 0, nil, false
			}
			return e.Group, decodeOgg(data), true
		}
	}
	return 0, nil, false
}
