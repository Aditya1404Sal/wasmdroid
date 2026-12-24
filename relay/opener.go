// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

// The program's Opener: open_phone and close_phone of the phones this program opens in tabs on this computer. It asks
// the relay on /agent/open (the token file proves it is the same user's), the relay opens the tab, and when the tab
// claimed its phone the program joins the link's room as any agent would; the tab accepts only this program's
// fingerprint. Each phone holds a request of the Linker (link.go) like a linked one, and closes through its ctl.

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// openTimes are the Opener's waits; tests shorten them. Zero is the default.
type openTimes struct {
	dial  time.Duration // the relay's socket
	say   time.Duration // an answer of the relay that has no wait of its own
	wait  time.Duration // one open_phone call, under the 55 s a tool has
	start time.Duration // the phone's whole start, from the call that began it
}

func (t *openTimes) get(which string) time.Duration {
	d, def := t.dial, 5*time.Second
	switch which {
	case "say":
		d = t.say
	case "wait":
		d, def = t.wait, 50*time.Second
	case "start":
		d, def = t.start, 15*time.Minute
	}
	if d == 0 {
		return def
	}
	return d
}

// Opened is the Opener of a program that has a relay on this computer at Port; Dir holds its token file ("" is
// tokenDir()).
type Opened struct {
	Link *Link
	Port int
	Dir  string

	times   openTimes
	mu      sync.Mutex
	pending []*pendingOpen // guarded by mu
	held    []openedPhone  // guarded by mu: the phones that were ready
}

// openedPhone is a phone this program opened that was ready, and whether it continued a saved phone.
type openedPhone struct {
	r         *linkReq
	continued bool
}

// pendingOpen is one open_phone from the first call until its phone is ready or the open failed.
type pendingOpen struct {
	o   *Opened
	key string // the lower-case name that was asked for, "" for none

	mu        sync.Mutex
	name      string // the tab's claimed name, "" before
	continued bool
	ph        Phone
	err       *AgentErr
	changed   chan struct{}
}

func (p *pendingOpen) update(f func()) {
	p.mu.Lock()
	f()
	close(p.changed)
	p.changed = make(chan struct{})
	p.mu.Unlock()
}

// fail ends the open: it is not pending any more when its callers hear it.
func (p *pendingOpen) fail(err *AgentErr) {
	p.o.remove(p)
	p.update(func() { p.err = err })
}

func relayNotRunning(port int) *AgentErr {
	return agentErr("relay_not_running", "no relay of this program's token answers on this computer's port %d: ask your user to start the relay (relay.sh, with WASMDROID_AGENT=open to allow phones for you) and call open_phone again", port)
}

func relayOld() *AgentErr {
	return agentErr("relay_old", "the relay on this computer is not this program's version: ask your user to run relay.sh again (and this program's agent.sh if they run a newer relay)")
}

func notAllowed() *AgentErr {
	return agentErr("not_allowed", "the person's relay runs without the allowance for phones of your own: ask your user to start it with WASMDROID_AGENT=open, or send you the link of a phone they opened")
}

func (o *Opened) dir() string {
	if o.Dir != "" {
		return o.Dir
	}
	return tokenDir()
}

// relay dials /agent/open and settles the versions: the open socket and the relay's welcome.
func (o *Opened) relay(ctx context.Context) (*websocket.Conn, welcomeMsg, *AgentErr) {
	b, err := os.ReadFile(tokenFile(o.dir(), o.Port))
	if err != nil {
		// No token: nothing listens (no relay), or a relay that has none (v0.0.2).
		c, derr := (&net.Dialer{Timeout: o.times.get("dial")}).DialContext(ctx, "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(o.Port)))
		if derr != nil {
			return nil, welcomeMsg{}, relayNotRunning(o.Port)
		}
		c.Close()
		old := relayOld()
		old.Text += "; or the relay was started with WASMDROID_RELAY_DIR: start it without, or give your AI client the same WASMDROID_RELAY_DIR"
		return nil, welcomeMsg{}, old
	}
	dctx, cancel := context.WithTimeout(ctx, o.times.get("dial"))
	defer cancel()
	url := "ws://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(o.Port)) + "/agent/open"
	c, res, err := websocket.Dial(dctx, url, &websocket.DialOptions{
		Subprotocols:    []string{openProtocol},
		HTTPHeader:      http.Header{"Authorization": {"Bearer " + strings.TrimSpace(string(b))}},
		CompressionMode: websocket.CompressionDisabled,
	})
	if err != nil {
		switch {
		case res == nil || res.StatusCode == http.StatusUnauthorized:
			return nil, welcomeMsg{}, relayNotRunning(o.Port)
		}
		return nil, welcomeMsg{}, relayOld()
	}
	c.SetReadLimit(ctlMax)
	if err := writeOpen(ctx, c, helloOut{"hello", openV, relayVersion}, o.times.get("say")); err != nil {
		c.CloseNow()
		return nil, welcomeMsg{}, relayOld()
	}
	m, err := readOpen(ctx, c, o.times.get("say"))
	w, ok := m.(welcomeMsg)
	if err != nil || !ok || w.Version != relayVersion {
		c.CloseNow()
		return nil, welcomeMsg{}, relayOld()
	}
	return c, w, nil
}

func writeOpen(ctx context.Context, c *websocket.Conn, m any, d time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	return c.Write(ctx, websocket.MessageText, encodeWire(m))
}

func readOpen(ctx context.Context, c *websocket.Conn, d time.Duration) (any, error) {
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	_, b, err := c.Read(ctx)
	if err != nil {
		return nil, err
	}
	return decodeToProgramOpen(b)
}

// Allowed asks the relay whether it runs with -agent-open.
func (o *Opened) Allowed(ctx context.Context) (bool, *AgentErr) {
	c, w, err := o.relay(ctx)
	if err != nil {
		return false, err
	}
	c.Close(websocket.StatusNormalClosure, "")
	return w.OpenAllowed, nil
}

// allow is what closing an opened phone needs.
func (o *Opened) allow(ctx context.Context) *AgentErr {
	ok, err := o.Allowed(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return notAllowed()
	}
	return nil
}

var screenSizes = map[string]string{"1440p": "1440", "1080p": "1080", "720p": "720", "480p": "480"}

// The rules of open_phone's arguments, which the relay checks too (the page checks the screen of a lite phone).
const (
	nameRule       = "a phone's name is 1 to 40 letters, digits, spaces, dashes and underscores, not only spaces: choose another name"
	liteRule       = "a lite phone is Android 17 only: set android to 17 or lite to false"
	liteScreenRule = "a lite phone runs at 480p only: leave screen out or ask for 480p"
)

// Open is open_phone: the phone of that name, or a new one in a new tab. It answers ready with the phone, or starting
// once its wait is over and the tab has claimed it; the next call with the name waits on the same open.
func (o *Opened) Open(ctx context.Context, args json.RawMessage, progress func(string)) (json.RawMessage, Phone, *AgentErr) {
	a := struct {
		Name, Android, Screen string
		Lite                  *bool
		Fresh                 bool
	}{Android: "17"}
	json.Unmarshal(args, &a)
	// Lite is the default on 17 only, when the screen is left out or is 480p; a 17 asked for another screen is a full phone.
	// Every other phone is 720p unless a screen is asked.
	lite := a.Android == "17" && (a.Screen == "" || a.Screen == "480p")
	if a.Lite != nil {
		lite = *a.Lite
	}
	if a.Screen == "" {
		a.Screen = "720p"
		if lite {
			a.Screen = "480p"
		}
	}
	name := strings.TrimSpace(a.Name)
	if (a.Name != "" || name != "") && !phoneNameRe.MatchString(name) {
		return nil, nil, agentErr("bad_target", nameRule)
	}
	if lite && a.Android != "17" {
		return nil, nil, agentErr("bad_target", liteRule)
	}
	screen, ok := screenSizes[a.Screen]
	if !ok {
		return nil, nil, agentErr("bad_target", "screen is 1440p, 1080p, 720p or 480p")
	}
	if lite && screen != "480" {
		return nil, nil, agentErr("bad_target", liteScreenRule)
	}
	req := openReq{V: openV, Name: name, Android: a.Android, Lite: lite, Screen: screen, Fresh: a.Fresh}
	key := strings.ToLower(name)

	o.mu.Lock()
	live := o.prune()
	for _, h := range live {
		if f := h.r.phoneFacts(); key != "" && strings.ToLower(f.Name) == key {
			o.mu.Unlock()
			if a.Fresh {
				return nil, nil, busyErr("name_taken", "", true)
			}
			return readyData(f.Name, h.continued), h.r.phoneOf(), nil
		}
	}
	p := o.find(key)
	if p == nil {
		if len(live)+len(o.pending) >= openPhonesMax {
			o.mu.Unlock()
			return nil, nil, agentErr("browser_full", "this program has %d phones open already: close_phone one of them first", openPhonesMax)
		}
		p = &pendingOpen{o: o, key: key, changed: make(chan struct{})}
		o.pending = append(o.pending, p)
		go o.run(p, req)
	}
	o.mu.Unlock()
	return o.await(ctx, p, progress)
}

// prune drops the held phones whose link ended and gives the rest; it needs o.mu.
func (o *Opened) prune() []openedPhone {
	out := o.held[:0:0]
	for _, h := range o.held {
		if !closedChan(h.r.finished) {
			out = append(out, h)
		}
	}
	o.held = out
	return out
}

// find is the open of that name (or, with no name, a nameless one no tab claimed yet); it needs o.mu.
func (o *Opened) find(key string) *pendingOpen {
	for _, p := range o.pending {
		p.mu.Lock()
		name := strings.ToLower(p.name)
		p.mu.Unlock()
		if (key != "" && (p.key == key || name == key)) || (key == "" && p.key == "" && name == "") {
			return p
		}
	}
	return nil
}

func (o *Opened) remove(p *pendingOpen) {
	o.mu.Lock()
	defer o.mu.Unlock()
	for i, q := range o.pending {
		if q == p {
			o.pending = append(o.pending[:i:i], o.pending[i+1:]...)
			return
		}
	}
}

func readyData(name string, continued bool) json.RawMessage {
	b, _ := json.Marshal(map[string]any{"state": "ready", "name": name, "continued": continued})
	return b
}

// await answers one open_phone call from the open's state, at most the call's wait.
func (o *Opened) await(ctx context.Context, p *pendingOpen, progress func(string)) (json.RawMessage, Phone, *AgentErr) {
	t := time.NewTimer(o.times.get("wait"))
	defer t.Stop()
	said := ""
	for {
		p.mu.Lock()
		name, cont, ph, err, changed := p.name, p.continued, p.ph, p.err, p.changed
		p.mu.Unlock()
		switch {
		case err != nil:
			return nil, nil, err
		case ph != nil:
			return readyData(name, cont), ph, nil
		}
		text := "Opening a browser tab for the phone"
		if name != "" {
			text = "The phone is loading in its tab"
		}
		if progress != nil && text != said {
			said = text
			progress(text)
		}
		select {
		case <-changed:
		case <-t.C:
			if name == "" {
				return nil, nil, agentErr("tab_waiting", "the new tab has not claimed a phone yet: it may wait for the person (the human check, or the browser's question about the local network): call open_phone again to wait on it")
			}
			b, _ := json.Marshal(map[string]any{"state": "starting", "name": name, "continued": cont})
			return b, nil, nil
		case <-ctx.Done():
			return nil, nil, ended(ctx, "open_phone was cancelled")
		}
	}
}

// run opens the tab through the relay and takes the phone: p's own goroutine, whatever the calls do.
func (o *Opened) run(p *pendingOpen, req openReq) {
	ctx, cancel := context.WithTimeout(context.Background(), o.times.get("start"))
	defer cancel()
	var r *linkReq
	if r = o.open(ctx, p, req); r == nil {
		return
	}
	ph, err := r.running(ctx)
	if err != nil {
		if ctx.Err() != nil {
			err = startOver()
		}
		// The request ends with the open, so its room is not joined again.
		r.do(func() { r.finish(err) })
		p.mu.Lock()
		name := p.name
		p.mu.Unlock()
		p.fail(notRun(r, name, err))
		return
	}
	p.mu.Lock()
	cont := p.continued
	p.mu.Unlock()
	o.mu.Lock()
	o.held = append(o.held, openedPhone{r, cont})
	o.mu.Unlock()
	o.remove(p)
	p.update(func() { p.ph = ph })
}

// notRun is open_phone's answer when its phone's link ended before the phone ran: a failed continue (the page's bye
// ended), or the tab's end in open_phone's words.
func notRun(r *linkReq, name string, err *AgentErr) *AgentErr {
	r.mu.Lock()
	why := r.byeWhy
	r.mu.Unlock()
	switch {
	case why == "ended":
		return agentErr("open_failed", "the phone %s could not continue from its save in the tab: open a new phone with another name, or ask your user to look at the tab", name)
	case err.Code == "link_ended" || err.Code == "link_lost":
		return agentErr(err.Code, "the phone's tab ended its link before the phone ran: call open_phone again, or ask your user to look at the tab")
	}
	return err
}

// open asks the relay and joins the room once the tab claimed the phone; nil with p failed otherwise.
func (o *Opened) open(ctx context.Context, p *pendingOpen, req openReq) *linkReq {
	req.Secret, req.Fp = o.Link.Make()
	if req.Fp == "" {
		p.fail(agentErr("timeout", "this program could not make its link certificate: call open_phone again"))
		return nil
	}
	c, w, aerr := o.relay(ctx)
	if aerr != nil {
		p.fail(aerr)
		return nil
	}
	defer c.CloseNow()
	if !w.OpenAllowed {
		p.fail(notAllowed())
		return nil
	}
	if err := writeOpen(ctx, c, openIn{"open", req}, o.times.get("say")); err != nil {
		p.fail(o.relayGone())
		return nil
	}
	m, err := readOpen(ctx, c, o.times.get("start"))
	if err != nil {
		var ew errWire
		switch {
		case errors.As(err, &ew):
			p.fail(relayOld())
		case ctx.Err() != nil:
			p.fail(startOver())
		default:
			p.fail(o.relayGone())
		}
		return nil
	}
	switch m := m.(type) {
	case errorMsg:
		switch m.Why {
		case "not_allowed":
			p.fail(notAllowed())
		case "bad":
			// The relay's own check of the same rules.
			p.fail(agentErr("bad_target", "%s; %s; %s", nameRule, liteRule, liteScreenRule))
		default:
			p.fail(agentErr("open_failed", "the relay could not open a browser tab: its terminal shows the address, which your user can open themselves; or set WASMDROID_BROWSER"))
		}
	case tabMsg:
		switch {
		case m.State == "waiting" || m.Why == "expired":
			p.fail(agentErr("tab_waiting", "no tab claimed the phone within 2 minutes: ask your user to look at the tab (the human check, or the browser's local network question), then call open_phone again"))
		case m.State == "busy":
			p.fail(busyErr(m.Why, req.Android, req.Fresh))
		default:
			cont := m.Continued != nil && *m.Continued
			r, jerr := o.Link.join(req.Secret, "", o.allow)
			if jerr != nil {
				p.fail(jerr)
				return nil
			}
			p.update(func() { p.name, p.continued = m.Name, cont })
			return r
		}
	default:
		p.fail(relayOld())
	}
	return nil
}

// startOver is open_phone's answer at the end of the phone's whole start.
func startOver() *AgentErr {
	return agentErr("tab_waiting", "the phone's tab did not connect within 15 minutes: ask your user to look at it")
}

// relayGone answers an open whose relay socket ended: the relay stopped (its port refuses) or started again, and the
// tab may be open already.
func (o *Opened) relayGone() *AgentErr {
	c, err := (&net.Dialer{Timeout: time.Second}).Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(o.Port)))
	if err != nil {
		return relayNotRunning(o.Port)
	}
	c.Close()
	return agentErr("tab_waiting", "the relay stopped while it opened the tab: ask your user to start the relay again and to look at the new tab, then call open_phone again")
}

func busyErr(why, android string, fresh bool) *AgentErr {
	switch why {
	case "bad_target":
		return agentErr("bad_target", "this browser's page does not serve Android %s: ask for a version it serves", android)
	case "browser_full":
		return agentErr("browser_full", "the person's browser runs as many phones as it can (8 in all, or %d that agents opened): close_phone one of yours, or ask your user to close a tab", openPhonesMax)
	case "name_taken":
		if !fresh {
			return agentErr("name_taken", "that name belongs to a phone of the person's, or to one this browser cannot continue: choose another name")
		}
		return agentErr("name_taken", "a phone of that name exists and you asked for a new one: use another name, or open_phone it without fresh to continue it")
	}
	return agentErr("phone_busy", "that phone is open in a tab already, with another agent or the person: use another name, or wait")
}

// phoneFacts and phoneOf read a request's phone.
func (r *linkReq) phoneFacts() phoneMsg {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.facts
}

func (r *linkReq) phoneOf() Phone {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.phone == nil {
		return nil
	}
	return r.phone
}
