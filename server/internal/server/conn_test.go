package server

import (
	"context"
	"testing"
	"time"
)

func TestRadioSilencieuseDeconnectee(t *testing.T) {
	c := &conn{}
	c.alive()
	done := make(chan struct{})
	go func() {
		c.watch(context.Background(), 60*time.Millisecond)
		close(done)
	}()
	for range 6 { // des nouvelles régulières la gardent
		time.Sleep(20 * time.Millisecond)
		c.alive()
	}
	select {
	case <-done:
		t.Fatal("coupée alors qu'elle donnait des nouvelles")
	default:
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("radio silencieuse gardée")
	}
}
