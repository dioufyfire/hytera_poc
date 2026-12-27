// ptt-server est le serveur d'une organisation : contrôle en WebSocket, voix en UDP chiffré.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/admin"
	"github.com/dioufyfire/hytera_poc/server/internal/alarm"
	"github.com/dioufyfire/hytera_poc/server/internal/audit"
	"github.com/dioufyfire/hytera_poc/server/internal/battery"
	"github.com/dioufyfire/hytera_poc/server/internal/duty"
	"github.com/dioufyfire/hytera_poc/server/internal/history"
	"github.com/dioufyfire/hytera_poc/server/internal/hub"
	"github.com/dioufyfire/hytera_poc/server/internal/journal"
	"github.com/dioufyfire/hytera_poc/server/internal/message"
	"github.com/dioufyfire/hytera_poc/server/internal/nearby"
	"github.com/dioufyfire/hytera_poc/server/internal/position"
	"github.com/dioufyfire/hytera_poc/server/internal/server"
	"github.com/dioufyfire/hytera_poc/server/internal/stats"
	"github.com/dioufyfire/hytera_poc/server/internal/store"
	"github.com/dioufyfire/hytera_poc/server/internal/trail"
	"github.com/dioufyfire/hytera_poc/server/internal/update"
	"github.com/dioufyfire/hytera_poc/server/internal/watch"
)

const usage = `Usage : ptt-server <commande> [options]

  init      crée le fichier de données avec un premier groupe
  admin     crée un administrateur de la console, ou lui donne un nouveau mot de passe
  brand     règle le nom, la couleur et le logo de l'organisation
  enroll    ajoute une radio et affiche son jeton
  dev-cert  crée un certificat de test pour le réseau local
  serve     démarre le serveur

ptt-server <commande> -h affiche les options.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	commands := map[string]func([]string) error{
		"init": initData, "admin": setAdmin, "brand": setBrand, "enroll": enroll, "dev-cert": devCert, "serve": serve,
	}
	run, ok := commands[os.Args[1]]
	if !ok {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err := run(os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "erreur :", err)
		os.Exit(1)
	}
}

func initData(args []string) error {
	f := flag.NewFlagSet("init", flag.ExitOnError)
	data := f.String("data", "ptt.json", "fichier de données")
	group := f.String("group", "Général", "nom du premier groupe")
	f.Parse(args)
	return store.Create(*data, *group)
}

func setAdmin(args []string) error {
	f := flag.NewFlagSet("admin", flag.ExitOnError)
	data := f.String("data", "ptt.json", "fichier de données")
	user := f.String("user", "admin", "nom d'utilisateur")
	f.Parse(args)
	st, err := store.Open(*data)
	if err != nil {
		return err
	}
	defer st.Close()
	password := rand.Text()
	if err := st.SetAdmin(*user, password); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "Mot de passe de %s, affiché une seule fois (à changer dans la console) :\n", *user)
	fmt.Println(password)
	return nil
}

// setBrand fait hors ligne ce que fait la page Personnalisation de la console, pour préparer une
// nouvelle instance avant son démarrage.
func setBrand(args []string) error {
	f := flag.NewFlagSet("brand", flag.ExitOnError)
	data := f.String("data", "ptt.json", "fichier de données")
	name := f.String("name", "", "nom de l'organisation (vide : inchangé)")
	color := f.String("color", "", "couleur principale, au format #rrggbb (vide : inchangée)")
	logo := f.String("logo", "", "image PNG, JPEG ou WebP du logo, ou - pour la lire sur l'entrée standard")
	f.Parse(args)
	st, err := store.Open(*data)
	if err != nil {
		return err
	}
	defer st.Close()
	if *name != "" || *color != "" {
		b := st.Brand()
		if *name != "" {
			b.Name = *name
		}
		if *color != "" {
			b.Color = *color
		}
		if err := st.SetBrand(b); err != nil {
			return err
		}
	}
	if *logo == "" {
		return nil
	}
	var image []byte
	if *logo == "-" {
		image, err = io.ReadAll(io.LimitReader(os.Stdin, store.MaxLogo+1))
	} else {
		image, err = os.ReadFile(*logo)
	}
	if err != nil {
		return err
	}
	return st.SetLogo(image)
}

func enroll(args []string) error {
	f := flag.NewFlagSet("enroll", flag.ExitOnError)
	data := f.String("data", "ptt.json", "fichier de données")
	id := f.String("id", "", "numéro de série de la radio (obligatoire)")
	label := f.String("label", "", "nom affiché (par défaut : le numéro de série)")
	priority := f.Int("priority", 0, "priorité de parole, plus grand = plus prioritaire")
	group := f.Uint("group", 1, "groupe autorisé")
	f.Parse(args)
	if *group > 65535 {
		return errors.New("groupe trop grand")
	}
	if *label == "" {
		*label = *id
	}
	st, err := store.Open(*data)
	if err != nil {
		return err
	}
	defer st.Close()
	token, err := st.AddDevice(store.Device{
		ID: *id, Label: *label, Priority: *priority, Groups: []uint16{uint16(*group)},
	})
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "Jeton de la radio, affiché une seule fois :")
	fmt.Println(token)
	return nil
}

func serve(args []string) error {
	f := flag.NewFlagSet("serve", flag.ExitOnError)
	data := f.String("data", "ptt.json", "fichier de données")
	listen := f.String("listen", ":8443", "adresse HTTPS")
	voice := f.String("voice", ":50001", "adresse UDP de la voix")
	publicPort := f.Int("voice-public-port", 0, "port UDP annoncé aux radios, s'il diffère")
	cert := f.String("cert", "", "certificat TLS")
	key := f.String("key", "", "clé privée TLS")
	proxy := f.Bool("behind-proxy", false, "HTTP sans TLS, uniquement derrière un proxy qui fait le TLS")
	web := f.String("console", "", "dossier de la console web compilée (console-web/dist)")
	historyKey := f.String("history-key", "", "fichier de clé des enregistrements vocaux, créé si besoin (par défaut history.key à côté des données)")
	f.Parse(args)
	if *historyKey == "" {
		*historyKey = filepath.Join(filepath.Dir(*data), "history.key")
	}
	if *proxy == (*cert != "" && *key != "") {
		return errors.New("indiquer soit -cert et -key, soit -behind-proxy")
	}

	lines := journal.New()
	log := slog.New(lines.Handler(slog.NewTextHandler(os.Stderr, nil)))
	st, err := store.Open(*data)
	if err != nil {
		return err
	}
	defer st.Close()
	addr, err := net.ResolveUDPAddr("udp", *voice)
	if err != nil {
		return err
	}
	udp, err := net.ListenUDP("udp", addr)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	h := hub.New(hub.DefaultLimits, time.Now)
	past, err := history.Open(filepath.Join(filepath.Dir(*data), "history"), *historyKey, st, log)
	if err != nil {
		return err
	}
	defer past.Close()
	counts, err := stats.Open(filepath.Join(filepath.Dir(*data), "stats"), log)
	if err != nil {
		return err
	}
	defer counts.Save()
	go func() {
		for range time.Tick(time.Minute) {
			counts.Save()
		}
	}()
	h.Record(past, counts)
	updates, err := update.Open(filepath.Join(filepath.Dir(*data), "app"), h.Send, log)
	if err != nil {
		return err
	}
	alarms := alarm.New(st, h, log)
	positions := position.Open(filepath.Join(filepath.Dir(*data), "positions.json"), log)
	defer positions.Save()
	go func() {
		for range time.Tick(time.Minute) {
			positions.Save()
		}
	}()
	tracks, err := trail.Open(filepath.Join(filepath.Dir(*data), "tracks"), func() int { return st.Recording().Days }, log)
	if err != nil {
		return err
	}
	positions.Record(tracks)
	go func() {
		for {
			tracks.Purge()
			positions.Purge()
			time.Sleep(time.Hour)
		}
	}()
	access, err := audit.Open(filepath.Join(filepath.Dir(*data), "audit"), log)
	if err != nil {
		return err
	}
	go func() {
		for {
			access.Purge()
			time.Sleep(24 * time.Hour)
		}
	}()
	batteries := battery.New()
	alerts := watch.New(st, h, positions, batteries, log, time.Now)
	alerts.Record(filepath.Join(filepath.Dir(*data), "alerts.jsonl"))
	go func() {
		for range time.Tick(15 * time.Second) {
			alerts.Check()
		}
	}()
	messages := message.Open(filepath.Join(filepath.Dir(*data), "messages.json"), st, h, log)
	defer messages.Save()
	go func() {
		for {
			messages.Purge()
			time.Sleep(time.Hour)
		}
	}()
	go func() {
		for range time.Tick(5 * time.Second) {
			messages.Save()
		}
	}()
	s := server.New(st, h, alarms, positions, batteries, messages, counts, updates, udp, *publicPort, log)
	onDuty := duty.New(st, time.Now)
	s.Duty(onDuty)
	around := nearby.Open(filepath.Dir(*data), st, positions, nearby.Google(nearby.GoogleGeolocation), log, time.Now)
	defer around.Save()
	go func() {
		for range time.Tick(time.Minute) {
			around.Save()
		}
	}()
	s.Nearby(around)
	go s.Run(ctx)
	mux := http.NewServeMux()
	s.Archive(past)
	mux.Handle("/", s.Handler())
	console := admin.New(st, h, alarms, positions, batteries, messages, past, lines, access, counts, updates, alerts, tracks, s.Console, *proxy, log)
	console.Duty(onDuty)
	console.Nearby(around)
	mux.Handle("/api/", console.Handler())
	if *web != "" {
		if _, err := os.Stat(filepath.Join(*web, "index.html")); err != nil {
			return fmt.Errorf("console web introuvable, la compiler d'abord : %w", err)
		}
		mux.Handle("GET /{$}", admin.Static(*web))
		mux.Handle("GET /assets/", admin.Static(*web))
	}
	if !st.HasAdmin() {
		log.Warn("aucun administrateur : en créer un avec « ptt-server admin », serveur arrêté")
	}
	hs := &http.Server{Addr: *listen, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		hs.Close() // les radios se reconnectent d'elles-mêmes
	}()

	log.Info("serveur prêt", "https", *listen, "voix", *voice, "radios", len(st.Devices()))
	if *proxy {
		err = hs.ListenAndServe()
	} else {
		err = hs.ListenAndServeTLS(*cert, *key)
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
