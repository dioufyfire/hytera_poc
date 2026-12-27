package history

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/hub"
	"github.com/dioufyfire/hytera_poc/server/internal/proto"
	"github.com/dioufyfire/hytera_poc/server/internal/store"
)

var voice = []byte{0x58, 1, 2, 3} // SILK, une trame de 60 ms

type peer struct{}

func (peer) Control(proto.Message) {}
func (peer) Voice(proto.Frame)     {}
func (peer) Close(string)          {}

type bench struct {
	*Recorder
	hub *hub.Hub
	st  *store.Store
}

func newBench(t *testing.T) *bench {
	path := filepath.Join(t.TempDir(), "ptt.json")
	if err := store.Create(path, "Général"); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	b := &bench{hub: hub.New(hub.DefaultLimits, time.Now), st: st}
	b.reopen(t, filepath.Join(t.TempDir(), "history"))
	return b
}

func (b *bench) reopen(t *testing.T, dir string) {
	r, err := Open(dir, dir+".key", b.st, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	b.Recorder = r
	b.hub.Record(r)
}

func (b *bench) radio(id string, priority int) *hub.Session {
	s := &hub.Session{Device: id, Label: "Radio " + id, Priority: priority, Allowed: []uint16{1}}
	b.hub.Connect(s, peer{}, func() {})
	b.hub.Join(s, 1)
	return s
}

func (b *bench) talk(s *hub.Session, seqs ...uint32) {
	b.hub.Request(s)
	for _, seq := range seqs {
		b.hub.Voice(s, proto.Frame{Kind: proto.KindVoice, Group: b.hub.GroupOf(s), Seq: seq, Opus: voice})
	}
}

func list(t *testing.T, r *Recorder, f Filter) []Entry {
	t.Helper()
	if f.Limit == 0 {
		f.Limit = 100
	}
	out, err := r.List(f)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestPrisesDeParole(t *testing.T) {
	b := newBench(t)
	a, chief := b.radio("A", 0), b.radio("CHEF", 5)
	b.talk(a) // sans voix : pas gardé
	b.hub.Release(a)
	b.talk(a, 0, 1, 4, 3) // 2 et 3 perdues, 3 arrive trop tard
	b.talk(chief, 0)      // coupe la parole, encore en cours à l'arrêt
	b.Close()

	l := list(t, b.Recorder, Filter{})
	if len(l) != 2 || l[0].From.Device != "CHEF" || l[1].From.Device != "A" || l[1].Ms != 300 || l[1].Group != 1 {
		t.Fatalf("historique : %+v", l)
	}
	raw, err := b.Audio(l[1].ID)
	if err != nil {
		t.Fatal(err)
	}
	if n := bytes.Count(raw, voice); n != 3 || !bytes.Contains(raw, []byte{0x5b, 1, 0x5b, 1}) {
		t.Errorf("%d trames, son : %x", n, raw)
	}
	checkPages(t, raw, 300*48)
	if l := list(t, b.Recorder, Filter{Device: "A"}); len(l) != 1 {
		t.Errorf("filtre par radio : %+v", l)
	}
	if l := list(t, b.Recorder, Filter{Limit: 1, Before: l[0].ID}); len(l) != 1 || l[0].From.Device != "A" {
		t.Errorf("suite : %+v", l)
	}
	if _, err := b.Audio(1); !errors.Is(err, os.ErrNotExist) {
		t.Error("enregistrement inconnu")
	}
}

func TestAppelsPrives(t *testing.T) {
	b := newBench(t)
	a, o := b.radio("A", 0), b.radio("B", 0)
	b.hub.Call(a, o.ID)
	b.talk(a, 0)
	b.hub.Release(a)
	b.hub.HangUp(a) // B n'a pas parlé
	b.hub.Call(a, o.ID)
	b.talk(o, 0)
	b.hub.HangUp(a)
	b.Close()

	calls, talks := []Entry{}, []Entry{}
	for _, e := range list(t, b.Recorder, Filter{Device: "B"}) {
		if e.Call {
			calls = append(calls, e)
		} else {
			talks = append(talks, e)
		}
	}
	if len(calls) != 2 || !calls[0].Answered || calls[1].Answered || calls[0].To.Label != "Radio B" {
		t.Errorf("appels : %+v", calls)
	}
	// Par défaut, la voix des appels privés n'est pas enregistrée.
	if len(talks) != 2 || talks[0].Audio || talks[1].Audio || talks[0].To.Device != "A" || talks[0].Group != 0 {
		t.Errorf("prises de parole : %+v", talks)
	}
}

func TestEffacement(t *testing.T) {
	b := newBench(t)
	b.Close()
	old := time.Now().UTC().AddDate(0, 0, -91).Format(dayFormat)
	recent := time.Now().UTC().AddDate(0, 0, -89).Format(dayFormat)
	for _, name := range []string{old, recent, "autre"} {
		if err := os.Mkdir(filepath.Join(b.dir, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	b.reopen(t, b.dir)
	b.Close()
	for name, want := range map[string]bool{old: false, recent: true, "autre": true} {
		if _, err := os.Stat(filepath.Join(b.dir, name)); (err == nil) != want {
			t.Errorf("%s gardé : %v", name, err == nil)
		}
	}
	if err := b.st.SetRecording(store.Recording{Days: 10}); err != nil {
		t.Fatal(err)
	}
	b.reopen(t, b.dir)
	b.Purge()
	b.Close()
	if _, err := os.Stat(filepath.Join(b.dir, recent)); err == nil {
		t.Error("durée raccourcie : le jour doit être effacé")
	}
}

func TestDureeDesPaquets(t *testing.T) {
	for _, c := range []struct {
		packet []byte
		count  int
		total  time.Duration
	}{
		{[]byte{0x58}, 1, 60 * time.Millisecond},    // SILK 60 ms
		{[]byte{0x7b, 3}, 3, 60 * time.Millisecond}, // hybride, 3 trames de 20 ms
		{[]byte{0xfc}, 1, 20 * time.Millisecond},    // CELT 20 ms
		{[]byte{0xe1}, 2, 5 * time.Millisecond},     // CELT, 2 trames de 2,5 ms
		{[]byte{0x7b}, 0, 0}, {nil, 0, 0}, {[]byte{0x7b, 63}, 0, 0},
	} {
		if n, d := frames(c.packet); n != c.count || d != c.total {
			t.Errorf("%x : %d, %v", c.packet, n, d)
		}
	}
}

// checkPages relit un fichier Ogg : sommes de contrôle, numéros de page et durée finale.
func checkPages(t *testing.T, raw []byte, granule uint64) {
	t.Helper()
	var last uint64
	for page := uint32(0); len(raw) > 0; page++ {
		if len(raw) < 27 || string(raw[:4]) != "OggS" || binary.LittleEndian.Uint32(raw[18:]) != page {
			t.Fatalf("page %d illisible", page)
		}
		size := 27 + int(raw[26])
		for _, n := range raw[27:size] {
			size += int(n)
		}
		p := bytes.Clone(raw[:size])
		want := binary.LittleEndian.Uint32(p[22:])
		clear(p[22:26])
		var crc uint32
		for _, b := range p {
			crc = crc<<8 ^ crcTable[byte(crc>>24)^b]
		}
		if crc != want {
			t.Errorf("page %d : somme de contrôle", page)
		}
		last = binary.LittleEndian.Uint64(p[6:])
		raw = raw[size:]
	}
	if last != granule {
		t.Errorf("durée : %d, attendu %d", last, granule)
	}
}

func TestMessagesManques(t *testing.T) {
	b := newBench(t)
	a, o, c := b.radio("A", 0), b.radio("B", 0), b.radio("C", 0)
	for i := range 4 {
		b.talk([]*hub.Session{a, o}[i%2], 0, 1, 2)
		b.hub.Release([]*hub.Session{a, o}[i%2])
	}
	b.talk(c, 0) // la radio qui demande : pas proposé
	b.hub.Release(c)
	b.Close()

	all := list(t, b.Recorder, Filter{})
	first := all[len(all)-1].Talk // A, entendu en entier
	missed, err := b.Missed(1, first, "C", time.Minute, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(missed) != 2 || missed[0].From.Device != "A" || missed[1].From.Device != "B" || missed[0].Talk >= missed[1].Talk {
		t.Fatalf("manqués : %+v", missed)
	}
	if l, _ := b.Missed(1, first, "C", time.Minute, 5); len(l) != 3 || l[0].From.Device != "B" {
		t.Errorf("tous les manqués : %+v", l)
	}
	if l, _ := b.Missed(1, missed[1].Talk, "C", time.Minute, 5); len(l) != 0 {
		t.Errorf("rien après le dernier : %+v", l)
	}
	group, packets, ok := b.Packets(missed[0].Talk)
	if !ok || group != 1 || len(packets) != 3 || !bytes.Equal(packets[2], voice) {
		t.Errorf("voix relue : %v %d %x", ok, group, packets)
	}
	if _, _, ok := b.Packets(12345); ok {
		t.Error("numéro inconnu")
	}
}

// record enregistre une prise de parole et rend son numéro et son fichier.
func record(t *testing.T, b *bench) (int64, string) {
	t.Helper()
	a := b.radio("A", 0)
	b.talk(a, 0, 1, 2)
	b.hub.Release(a)
	b.Close()
	id := list(t, b.Recorder, Filter{})[0].ID
	return id, b.file(id)
}

func TestChiffrement(t *testing.T) {
	b := newBench(t)
	id, path := record(t, b)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !isSealed(raw) || bytes.Contains(raw, voice) || bytes.Contains(raw, []byte("Opus")) {
		t.Fatalf("fichier en clair : %x", raw)
	}
	if info, err := os.Stat(b.dir + ".key"); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("droits de la clé : %v, %v", info, err)
	}
	sound, err := b.Audio(id)
	if err != nil || !isClear(sound) {
		t.Fatalf("relecture : %v", err)
	}

	// Modifié, tronqué ou mis à la place d'un autre : refusé.
	if _, err := b.keys.open(id+1, raw); !errors.Is(err, ErrUnreadable) {
		t.Errorf("autre numéro : %v", err)
	}
	for _, bad := range [][]byte{nil, raw[:10], raw[:headerSize], raw[:len(raw)-1], append(bytes.Clone(raw[:len(raw)-1]), raw[len(raw)-1]^1)} {
		if _, err := b.keys.open(id, bad); !errors.Is(err, ErrUnreadable) {
			t.Errorf("fichier abîmé de %d octets : %v", len(bad), err)
		}
	}
	// Même clé après un redémarrage.
	b.reopen(t, b.dir)
	defer b.Close()
	if again, err := b.Audio(id); err != nil || !bytes.Equal(again, sound) {
		t.Errorf("après redémarrage : %v", err)
	}
}

func TestAnciensEnregistrements(t *testing.T) {
	b := newBench(t)
	id, path := record(t, b)
	sound, err := b.Audio(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, sound, 0o600); err != nil { // comme avant le chiffrement
		t.Fatal(err)
	}
	if again, err := b.Audio(id); err != nil || !bytes.Equal(again, sound) {
		t.Errorf("ancien fichier illisible : %v", err)
	}
	b.reopen(t, b.dir)
	<-b.sealed
	raw, _ := os.ReadFile(path)
	if !isSealed(raw) {
		t.Error("ancien fichier resté en clair")
	}
	if again, err := b.Audio(id); err != nil || !bytes.Equal(again, sound) {
		t.Errorf("ancien fichier illisible une fois chiffré : %v", err)
	}
	b.Close()
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".tmp-*")); len(left) != 0 {
		t.Errorf("fichiers temporaires oubliés : %v", left)
	}
	b.reopen(t, b.dir) // déjà chiffré : intact
	b.Close()
	if again, _ := os.ReadFile(path); !bytes.Equal(again, raw) {
		t.Error("chiffré une deuxième fois")
	}
}

func TestClePerdue(t *testing.T) {
	b := newBench(t)
	id, path := record(t, b)
	key := b.dir + ".key"
	first, err := os.ReadFile(key)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	if err := os.Remove(key); err != nil {
		t.Fatal(err)
	}
	b.reopen(t, b.dir) // une nouvelle clé : le serveur continue d'enregistrer
	<-b.sealed
	b.Close()
	if _, err := b.Audio(id); !errors.Is(err, ErrUnreadable) {
		t.Errorf("sans la clé : %v", err)
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
		t.Error("fichier illisible modifié")
	}
	// L'ancienne clé remise devant la nouvelle : tout est relu.
	second, _ := os.ReadFile(key)
	if err := os.WriteFile(key, append(first, second...), 0o600); err != nil {
		t.Fatal(err)
	}
	b.reopen(t, b.dir)
	b.Close()
	if _, err := b.Audio(id); err != nil {
		t.Errorf("clé remise : %v", err)
	}
	if len(b.keys.keys) != 2 {
		t.Errorf("clés : %d", len(b.keys.keys))
	}
	// Un fichier de clés abîmé arrête le démarrage au lieu d'écrire en clair.
	for _, bad := range []string{"", "pas une clé\n"} {
		os.WriteFile(key, []byte(bad), 0o600)
		if _, err := Open(b.dir, key, b.st, b.log); err == nil {
			t.Errorf("fichier de clés %q accepté", bad)
		}
	}
}
