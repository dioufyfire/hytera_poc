// Package client est une radio en Go : il sert aux tests et à la radio simulée.
package client

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"github.com/dioufyfire/hytera_poc/server/internal/proto"
)

const helloEvery = 15 * time.Second

type Options struct {
	URL     string // wss://hôte/v1/radio
	TLS     *tls.Config
	Device  string
	Token   string
	NoUDP   bool // force la voix sur la WebSocket
	Version int  // versionCode annoncé, 0 : non annoncé

	// Appelés depuis les goroutines de réception.
	OnControl func(proto.Message)
	OnVoice   func(f proto.Frame, udp bool)
}

type Client struct {
	Welcome proto.Message

	opt     Options
	ws      *websocket.Conn
	udp     net.Conn
	cipher  *proto.Cipher
	udpOK   atomic.Bool // le serveur a confirmé un hello
	ctx     context.Context
	cancel  context.CancelFunc
	mu      sync.Mutex
	counter uint64
	replay  proto.Replay // utilisé seulement par readUDP
}

// Dial se connecte et s'authentifie. La liaison vit jusqu'à Close, une erreur ou la fin de ctx.
func Dial(ctx context.Context, opt Options) (*Client, error) {
	u, err := url.Parse(opt.URL)
	if err != nil {
		return nil, err
	}
	hc := &http.Client{Transport: &http.Transport{TLSClientConfig: opt.TLS}}
	dialCtx, stop := context.WithTimeout(ctx, 10*time.Second)
	defer stop()
	ws, _, err := websocket.Dial(dialCtx, opt.URL, &websocket.DialOptions{HTTPClient: hc})
	if err != nil {
		return nil, err
	}
	c := &Client{opt: opt, ws: ws}
	c.ctx, c.cancel = context.WithCancel(ctx)
	if err := c.handshake(dialCtx, u.Hostname()); err != nil {
		c.Close()
		return nil, err
	}
	go c.readWS()
	go c.keepaliveLoop()
	if c.udp != nil {
		go c.readUDP()
		go c.helloLoop()
	}
	return c, nil
}

func (c *Client) handshake(ctx context.Context, host string) error {
	if err := c.Send(proto.Message{Type: proto.TypeAuth, Device: c.opt.Device, Token: c.opt.Token, Version: c.opt.Version}); err != nil {
		return err
	}
	_, data, err := c.ws.Read(ctx)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &c.Welcome); err != nil {
		return err
	}
	if c.Welcome.Type != proto.TypeWelcome {
		return fmt.Errorf("connexion refusée : %s", c.Welcome.Code)
	}
	if c.cipher, err = proto.NewCipher(c.Welcome.VoiceKey); err != nil || c.opt.NoUDP {
		return err
	}
	c.udp, err = net.Dial("udp", net.JoinHostPort(host, strconv.Itoa(c.Welcome.UDPPort)))
	return err
}

func (c *Client) Send(m proto.Message) error {
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return c.ws.Write(c.ctx, websocket.MessageText, data)
}

// UDPReady indique si la voix passe en UDP.
func (c *Client) UDPReady() bool { return c.udpOK.Load() }

// Voice envoie 60 ms d'Opus, en UDP si possible.
func (c *Client) Voice(group uint16, seq uint32, opus []byte) error {
	f := proto.Frame{Kind: proto.KindVoice, Group: group, Seq: seq, Opus: opus}
	if c.UDPReady() {
		return c.sendUDP(f)
	}
	return c.ws.Write(c.ctx, websocket.MessageBinary, f.Encode())
}

func (c *Client) sendUDP(f proto.Frame) error {
	c.mu.Lock()
	c.counter++
	counter := c.counter
	c.mu.Unlock()
	_, err := c.udp.Write(c.cipher.Seal(proto.ToServer, c.Welcome.Session, counter, f.Encode()))
	return err
}

// Done se ferme quand la liaison est perdue.
func (c *Client) Done() <-chan struct{} { return c.ctx.Done() }

func (c *Client) Close() {
	c.cancel()
	c.ws.CloseNow()
	if c.udp != nil {
		c.udp.Close()
	}
}

// keepaliveLoop donne signe de vie au rythme demandé par le serveur, comme une radio.
func (c *Client) keepaliveLoop() {
	if c.Welcome.Keepalive <= 0 {
		return
	}
	tick := time.NewTicker(time.Duration(c.Welcome.Keepalive) * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-tick.C:
			c.Send(proto.Message{Type: proto.TypeKeepalive})
		}
	}
}

func (c *Client) helloLoop() {
	every := 500 * time.Millisecond // insiste au début, le premier peut se perdre
	for {
		c.sendUDP(proto.Frame{Kind: proto.KindHello})
		if c.UDPReady() {
			every = helloEvery
		}
		select {
		case <-c.ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

func (c *Client) readWS() {
	defer c.Close()
	for {
		kind, data, err := c.ws.Read(c.ctx)
		if err != nil {
			return
		}
		if kind == websocket.MessageBinary {
			if f, err := proto.DecodeFrame(data); err == nil && c.opt.OnVoice != nil {
				c.opt.OnVoice(f, false)
			}
			continue
		}
		var m proto.Message
		if json.Unmarshal(data, &m) == nil && c.opt.OnControl != nil {
			c.opt.OnControl(m)
		}
	}
}

func (c *Client) readUDP() {
	buf := make([]byte, proto.MaxDatagram+1)
	for {
		n, err := c.udp.Read(buf)
		if c.ctx.Err() != nil {
			return
		}
		if err != nil { // par exemple port fermé : la voix reste sur la WebSocket
			time.Sleep(100 * time.Millisecond)
			continue
		}
		_, counter, ok := proto.ParseHeader(buf[:n])
		if !ok {
			continue
		}
		plain, err := c.cipher.Open(proto.ToDevice, counter, buf[:n])
		if err != nil {
			continue
		}
		if ok, _ := c.replay.Accept(counter); !ok {
			continue
		}
		f, err := proto.DecodeFrame(plain)
		switch {
		case err != nil:
		case f.Kind == proto.KindHello:
			c.udpOK.Store(true)
		case f.Kind == proto.KindVoice && c.opt.OnVoice != nil:
			c.opt.OnVoice(f, true)
		}
	}
}
