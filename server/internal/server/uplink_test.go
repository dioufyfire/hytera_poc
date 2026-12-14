package server

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestRetardDeLaVoixRecue(t *testing.T) {
	var out bytes.Buffer
	log := slog.New(slog.NewTextHandler(&out, nil))
	start := time.Unix(1000, 0)
	at := func(ms int) time.Time { return start.Add(time.Duration(ms) * time.Millisecond) }
	var u uplink
	u.frame(0, true, at(0)) // sans demande : ignorée
	u.ask(at(0))
	// Les dix premières trames arrivent ensemble à 1000 ms, puis le rythme est normal. La 12 est perdue.
	for seq := range 20 {
		if seq != 12 {
			u.frame(uint32(seq), true, at(max(1000, 460+seq*60)))
		}
	}
	u.report(log)
	for _, want := range []string{"trames=19", "perdues=1", "udp=true", "premiere_ms=1000", "retard_debut_ms=540", "retard_max_ms=540"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("%s absent de %s", want, out.String())
		}
	}
	out.Reset()
	u.report(log)
	if out.Len() != 0 {
		t.Error("bilan sans voix")
	}
}
