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

	TypePosition = "position"

	// Serveur vers radio.
	TypeWelcome  = "welcome"
	TypeJoined   = "joined"
	TypePresence = "presence"
	TypeGranted  = "floor_granted"
	TypeDenied   = "floor_denied"
	TypeRevoked  = "floor_revoked"
	TypeTaken    = "floor_taken"
	TypeIdle     = "floor_idle"
	TypeError    = "error"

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
	ID    uint32 `json:"id"`
	Label string `json:"label"`           // radio en détresse
	Group uint16 `json:"group,omitempty"` // groupe prévenu
}

type Position struct {
	Lat      float64 `json:"lat"`
	Lon      float64 `json:"lon"`
	Accuracy float64 `json:"accuracy"` // rayon en mètres
	Age      int     `json:"age"`      // secondes écoulées depuis la mesure
}

// Message est l'enveloppe unique des messages de contrôle : seuls les champs utiles au type sont remplis.
type Message struct {
	Type string `json:"type"`

	Device string `json:"device,omitempty"` // auth
	Token  string `json:"token,omitempty"`  // auth

	Group uint16 `json:"group,omitempty"` // join, joined, presence, floor_*

	Session  uint32  `json:"session,omitempty"`   // welcome
	VoiceKey []byte  `json:"voice_key,omitempty"` // welcome, en base64
	UDPPort  int     `json:"udp_port,omitempty"`  // welcome
	Groups   []Group `json:"groups,omitempty"`    // welcome
	Locate   bool    `json:"locate,omitempty"`    // welcome : la radio doit envoyer sa position

	Position *Position `json:"position,omitempty"` // position

	Online  []string `json:"online,omitempty"`  // presence
	Speaker *Speaker `json:"speaker,omitempty"` // joined, floor_denied, floor_taken

	Key   string `json:"key,omitempty"`   // identifie l'alerte, choisie par la radio en détresse et connue d'elle seule
	Alarm *Alarm `json:"alarm,omitempty"` // sos, sos_received, sos_cleared
	By    string `json:"by,omitempty"`    // sos_cleared : le responsable

	Reason string `json:"reason,omitempty"` // floor_revoked
	Code   string `json:"code,omitempty"`   // error
}
