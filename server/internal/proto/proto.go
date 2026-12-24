// Package proto définit le protocole v1 entre les radios et le serveur.
// La description complète est dans docs/PROTOCOLE.md.
package proto

// Types de messages de contrôle (JSON, sur la WebSocket).
const (
	// Radio vers serveur.
	TypeAuth    = "auth"
	TypeJoin    = "join"
	TypeRequest = "floor_request"
	TypeRelease = "floor_release"
	TypeSOS     = "sos" // aussi du serveur vers les radios du groupe

	TypePosition     = "position"
	TypeScan         = "scan" // Wi-Fi et antennes captés, pour situer la radio sans GPS
	TypeBattery      = "battery"
	TypeUpdateStatus = "update_status"
	TypeContacts     = "contacts" // aussi la réponse du serveur
	TypeCall         = "call"
	TypeHangUp       = "call_end"

	TypeKeepalive = "keepalive" // signe de vie de la radio ; le serveur répond par le même type
	TypeMissed    = "missed"    // dans les deux sens : demande puis liste des messages manqués

	TypeDuty         = "duty" // la radio annonce qu'elle passe hors service (off) ou reprend le service
	TypeText         = "text" // message écrit, dans les deux sens
	TypeTextReceived = "text_received"
	TypeTextRead     = "text_read"

	// Serveur vers radio.
	TypeWelcome  = "welcome"
	TypeUpdate   = "update" // nouvelle version de l'application à installer
	TypeJoined   = "joined"
	TypePresence = "presence"
	TypeGranted  = "floor_granted"
	TypeDenied   = "floor_denied"
	TypeRevoked  = "floor_revoked"
	TypeTaken    = "floor_taken"
	TypeIdle     = "floor_idle"
	TypeError    = "error"
	TypeLocate   = "locate" // la localisation est coupée ou reprend (heures de service, SOS) : voir Locate

	TypeCallStarted = "call_started" // appel privé : group est le canal à utiliser pour parler
	TypeCallEnded   = "call_ended"   // suivi de joined
	TypeCallFailed  = "call_failed"

	TypeTextSent   = "text_sent"   // le serveur a enregistré le message de la radio
	TypeTextFailed = "text_failed" // message refusé : ne pas le renvoyer

	TypeSOSReceived = "sos_received" // à la radio en détresse : le serveur a bien l'alerte
	TypeSOSCleared  = "sos_cleared"  // à tous : un responsable a pris l'alerte en charge
)

// Codes d'erreur.
const (
	ErrAuth       = "auth"        // radio inconnue, désactivée ou jeton faux
	ErrGroup      = "group"       // groupe inconnu ou non autorisé
	ErrBadMessage = "bad_message" // message illisible ou inattendu
	ErrReplaced   = "replaced"    // la même radio s'est connectée ailleurs
	ErrUpdated    = "updated"     // réglages modifiés : se reconnecter pour les recevoir
)

// Raisons de floor_revoked.
const (
	RevokedPriority = "priority" // un utilisateur plus prioritaire a pris la parole
	RevokedTimeout  = "timeout"  // durée maximale atteinte, ou plus de voix reçue

	SOSLoneWorker = "lone_worker" // sos : le travailleur isolé n'a pas répondu
)

// Raisons de call_ended et call_failed.
const (
	CallEnded   = "ended"   // l'un des deux a raccroché ou est parti
	CallIdle    = "idle"    // long silence
	CallBusy    = "busy"    // déjà en appel, en train de parler ou en SOS
	CallOffline = "offline" // plus connecté
)

type Group struct {
	ID   uint16 `json:"id"`
	Name string `json:"name"`
}

type Speaker struct {
	Session uint32 `json:"session"`
	Label   string `json:"label"`
}

type Alarm struct {
	ID     uint32 `json:"id"`
	Reason string `json:"reason,omitempty"` // lone_worker : pas de réponse du travailleur isolé
	Label  string `json:"label"`            // radio en détresse
	Group  uint16 `json:"group,omitempty"`  // groupe prévenu
}

type Position struct {
	Lat      float64 `json:"lat"`
	Lon      float64 `json:"lon"`
	Accuracy float64 `json:"accuracy"`        // rayon en mètres
	Age      int     `json:"age"`             // secondes écoulées depuis la mesure
	Speed    float64 `json:"speed,omitempty"` // km/h, si le GPS la donne
}

// Scan est ce que la radio capte autour d'elle. Sans Position, son GPS n'a rien trouvé ; avec, le serveur
// apprend où sont ces Wi-Fi.
type Scan struct {
	Wifi     []Wifi    `json:"wifi,omitempty"`
	Cells    []Cell    `json:"cells,omitempty"` // la première est celle qu'utilise la radio
	Age      int       `json:"age"`             // secondes écoulées depuis le relevé
	Position *Position `json:"position,omitempty"`
}

type Wifi struct {
	MAC string `json:"mac"`
	DBm int    `json:"dbm"`
}

type Cell struct {
	Radio string `json:"radio"` // gsm, umts, lte
	MCC   int    `json:"mcc"`
	MNC   int    `json:"mnc"`
	LAC   int    `json:"lac"` // TAC en LTE
	CID   int    `json:"cid"`
	DBm   int    `json:"dbm,omitempty"`
}

type Battery struct {
	Level    int  `json:"level"` // pourcentage
	Charging bool `json:"charging"`
}

// Text est un message écrit. La radio envoie text avec group ou reply ; pour un accusé, id suffit.
type Text struct {
	ID    uint32 `json:"id,omitempty"`
	Label string `json:"label,omitempty"` // expéditeur
	Group uint16 `json:"group,omitempty"` // absent : message privé
	Reply uint32 `json:"reply,omitempty"` // répond à l'expéditeur de ce message
	Text  string `json:"text,omitempty"`
	Age   int    `json:"age,omitempty"` // secondes écoulées depuis l'envoi
}

// Missed est une prise de parole qu'une radio a pu manquer pendant une coupure.
type Missed struct {
	Talk  uint64 `json:"talk"`
	Label string `json:"label"`           // qui parlait
	Age   int    `json:"age"`             // secondes écoulées depuis le début
	Ms    int64  `json:"ms"`              // durée
	Audio bool   `json:"audio,omitempty"` // enregistrée : peut être rejouée par /v1/talk
}

// Update propose une version de l'application, à télécharger à /v1/app?version=.
type Update struct {
	Version int    `json:"version"`
	Name    string `json:"name"`
	Size    int    `json:"size"`
	SHA256  string `json:"sha256"`
}

// UpdateStatus est envoyé par la radio pendant une mise à jour.
type UpdateStatus struct {
	State  string `json:"state"` // download, install, failed
	Reason string `json:"reason,omitempty"`
}

// Message est l'enveloppe unique des messages de contrôle : seuls les champs utiles au type sont remplis.
type Message struct {
	Type string `json:"type"`

	Device string `json:"device,omitempty"` // auth
	Token  string `json:"token,omitempty"`  // auth

	Version     int           `json:"version,omitempty"`       // auth : versionCode de l'application
	VersionName string        `json:"version_name,omitempty"`  // auth
	Update      *Update       `json:"update,omitempty"`        // welcome, update
	Status      *UpdateStatus `json:"update_status,omitempty"` // update_status

	Group uint16 `json:"group,omitempty"` // join, joined, presence, floor_*, call_started

	Session    uint32  `json:"session,omitempty"`     // welcome ; call : la session appelée
	Label      string  `json:"label,omitempty"`       // welcome : nom de la radio, donné dans la console
	VoiceKey   []byte  `json:"voice_key,omitempty"`   // welcome, en base64
	UDPPort    int     `json:"udp_port,omitempty"`    // welcome
	Groups     []Group `json:"groups,omitempty"`      // welcome
	Locate     bool    `json:"locate,omitempty"`      // welcome, locate : la radio doit envoyer sa position
	Off        bool    `json:"off,omitempty"`         // duty : l'agent est hors service, sa radio ne le localise plus
	Nearby     bool    `json:"nearby,omitempty"`      // welcome, locate : sans GPS, la radio doit envoyer scan
	LoneWorker int     `json:"lone_worker,omitempty"` // welcome : minutes entre deux appuis demandés, 0 : non
	All        bool    `json:"all,omitempty"`         // floor_taken, floor_granted : annonce générale
	Keepalive  int     `json:"keepalive,omitempty"`   // welcome : secondes entre deux keepalive de la radio

	Position *Position `json:"position,omitempty"` // position
	Battery  *Battery  `json:"battery,omitempty"`  // battery
	Scan     *Scan     `json:"scan,omitempty"`     // scan

	Online  []string `json:"online,omitempty"`  // presence
	Speaker *Speaker `json:"speaker,omitempty"` // joined, floor_denied, floor_taken ; call_started : le correspondant

	Contacts []Speaker `json:"contacts,omitempty"` // contacts
	Caller   bool      `json:"caller,omitempty"`   // call_started : c'est vous qui appelez

	Talk    uint64   `json:"talk,omitempty"`    // floor_taken, floor_idle : numéro de la prise de parole ; missed : dernière entendue
	Frames  int      `json:"frames,omitempty"`  // floor_idle : trames relayées
	Missed  []Missed `json:"missed,omitempty"`  // missed : du plus ancien au plus récent
	Offline int      `json:"offline,omitempty"` // missed : secondes passées sans réseau, si la radio n'a rien entendu en entier avant

	Text  *Text    `json:"text,omitempty"`  // text, text_received, text_read
	Texts []string `json:"texts,omitempty"` // welcome : messages que la radio propose d'envoyer

	Key   string `json:"key,omitempty"`   // sos, text : choisie par la radio, la même à chaque renvoi
	Alarm *Alarm `json:"alarm,omitempty"` // sos, sos_received, sos_cleared
	By    string `json:"by,omitempty"`    // sos_cleared : le responsable

	Reason string `json:"reason,omitempty"` // floor_revoked, call_ended, call_failed ; sos : lone_worker
	Code   string `json:"code,omitempty"`   // error
}
