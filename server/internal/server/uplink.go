package server

import (
	"log/slog"
	"time"
)

const (
	frameTime = 60 * time.Millisecond
	newTalk   = 10 // recul du numéro de trame qui annonce une nouvelle prise de parole
)

// uplink mesure comment la voix d'une radio arrive au serveur, pour savoir si un retard vient de
// celui qui parle. La radio envoie une trame toutes les 60 ms : ce qui s'en écarte vient de son réseau.
// Utilisé sous le verrou de conn.
type uplink struct {
	asked time.Time // demande de parole
	first time.Time // première trame
	start time.Duration
	fastest,
	slowest time.Duration // écart au rythme normal
	frames int
	last   uint32
	udp    bool
}

func (u *uplink) ask(now time.Time) { *u = uplink{asked: now} }

func (u *uplink) frame(seq uint32, udp bool, now time.Time) {
	if u.asked.IsZero() || u.frames > 0 && seq+newTalk < u.last {
		return
	}
	if u.frames == 0 {
		u.first, u.udp = now, udp
	}
	offset := now.Sub(u.first) - time.Duration(seq)*frameTime
	if u.frames == 0 {
		u.start, u.fastest, u.slowest = offset, offset, offset
	}
	u.fastest, u.slowest = min(u.fastest, offset), max(u.slowest, offset)
	u.frames++
	u.last = max(u.last, seq)
}

// report écrit le bilan de la prise de parole et repart de zéro.
func (u *uplink) report(log *slog.Logger) {
	if u.frames > 0 {
		log.Info("voix reçue de la radio", "trames", u.frames, "perdues", int(u.last)+1-u.frames, "udp", u.udp,
			"premiere_ms", u.first.Sub(u.asked).Milliseconds(), // demande, accord, bip et première trame
			"retard_debut_ms", (u.start - u.fastest).Milliseconds(),
			"retard_max_ms", (u.slowest - u.fastest).Milliseconds())
	}
	*u = uplink{}
}
