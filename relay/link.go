// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

// The Linker. connect_phone joins a link's room as the agent (the share's get side, ported from share.ts): the
// commitment, the MAC'd hello with the client's name, the two words; the page's offer checked and answered without
// addresses; candidates only after the person's Accept. Then the page's three data channels: calls on ctl (a tick every
// tickEvery while one is in flight), install_app's file on file, the phone's internet on net. One request per link:
// connect_phone again with the same link waits on it, and a link this program holds answers its phone at once. Each
// request runs on one goroutine, its loop; the room's and pion's events post to it.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/pion/webrtc/v4"
)

// linkTimes are the link's waits; tests shorten them.
type linkTimes struct {
	roomPing time.Duration   // the room's ping; no first message on a socket in twice this drops it
	back     []time.Duration // the waits before each comeback
	noPath   time.Duration   // no channel this long after Accept is no_path
	lost     time.Duration   // a call without a channel answers link_lost after this
	letGo    time.Duration   // the phone is let go after this without a channel
	unstable time.Duration   // a connection disconnected this long is lost
	gone     time.Duration   // after the room's gone, the page's ctl pong within this
	keep     time.Duration   // an ended request's answer waits this long for the next connect_phone
	flush    time.Duration   // a bye's time to go out
	settle   time.Duration   // an opened tab's end, after its closed: its room's gone or its channels' close, within this
	retry    time.Duration   // an opened phone's room that the tab has not opened yet: the next join, after this
	tabRoom  time.Duration   // and the joins of that room end after this many retries' worth
}

var linkDefaults = linkTimes{
	roomPing: 30 * time.Second,
	back:     []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second},
	noPath:   30 * time.Second,
	lost:     30 * time.Second,
	letGo:    60 * time.Second,
	unstable: 5 * time.Second,
	gone:     2 * time.Second,
	keep:     2 * time.Minute,
	flush:    time.Second,
	settle:   2 * time.Second,
	retry:    5 * time.Second,
	tabRoom:  openIDLife,
}

// fileMargin: before the call's limit by this, a file not all sent answers that the link is too slow.
const fileMargin = time.Second

// imageMax: a picture's bytes at most.
const imageMax = 64 << 20

// tickEvery: the program's tick on ctl while a call is in flight; the page's waits run on it in a hidden tab.
const tickEvery = 50 * time.Millisecond

// Link is the Linker: the agent's side of people's phone links on the site at Origin.
type Link struct {
	Origin string
	// Dial opens the room's socket; nil is dialRoom (no Origin header, User-Agent wasmdroid-mcp/<relayVersion>).
	Dial func(ctx context.Context, url string) (*websocket.Conn, error)
	Now  func() time.Time // nil is time.Now

	times  linkTimes                   // zero: linkDefaults
	tune   func(*webrtc.SettingEngine) // pion's settings (tests: loopback only)
	refuse func(netip.Addr) bool       // the phone's internet: nil is defaultRefuse
	drop   func(Phone, *AgentErr)      // a phone whose link ended, with the end its handle answers (the server's Phones.Drop)
	once   sync.Once
	kit    peerKit

	mu   sync.Mutex
	reqs map[string]*linkReq // guarded by mu, by room id
}

func (l *Link) setup() {
	l.once.Do(func() {
		if l.times.roomPing == 0 {
			l.times = linkDefaults
		}
	})
}

func (l *Link) now() time.Time {
	if l.Now != nil {
		return l.Now()
	}
	return time.Now()
}

// Make is a link for a phone this program opens: its secret and this run's fingerprint, which the tab accepts.
func (l *Link) Make() (secret, fp string) {
	kit, err := l.kit.get(l.tune)
	if err != nil {
		return "", ""
	}
	return newSecret(), kit.fp
}

// Connect is connect_phone: waiting with the two words as soon as they are known, then (called again) ready with the
// phone after the person's Accept, at most wait.
func (l *Link) Connect(ctx context.Context, link, who string, wait time.Duration, progress func(string)) (json.RawMessage, Phone, *AgentErr) {
	secret, aerr := parseLink(l.Origin, link)
	if aerr != nil {
		return nil, nil, aerr
	}
	k, err := deriveKeys(secret, linkNames)
	if err != nil {
		return nil, nil, agentErr("link_bad", "the link's secret is cut or changed: ask your user for the link from the phone's AI panel")
	}
	l.setup()
	kit, err := l.kit.get(l.tune)
	if err != nil {
		return nil, nil, agentErr("timeout", "this program could not make its link certificate: call connect_phone again")
	}
	return l.request(k, who, kit, nil).await(ctx, wait, progress)
}

// join is the request for a phone this program opened: its link is the one Make gave, and the room's 4404 before the
// tab opened it is tried again. closeOK says whether closing the phone's tab is allowed.
func (l *Link) join(secret, who string, closeOK func(context.Context) *AgentErr) (*linkReq, *AgentErr) {
	k, err := deriveKeys(secret, linkNames)
	if err != nil {
		return nil, agentErr("link_bad", "the phone's link is cut or changed")
	}
	l.setup()
	kit, err := l.kit.get(l.tune)
	if err != nil {
		return nil, agentErr("timeout", "this program could not make its link certificate: call open_phone again")
	}
	return l.request(k, who, kit, closeOK), nil
}

// Bye says goodbye on every link this program holds or asks for.
func (l *Link) Bye(ctx context.Context) {
	l.mu.Lock()
	reqs := l.reqs
	l.reqs = nil
	l.mu.Unlock()
	var all []<-chan struct{}
	for _, r := range reqs {
		all = append(all, r.leave("left"))
	}
	for _, done := range all {
		select {
		case <-done:
		case <-ctx.Done():
			return
		}
	}
}

func (l *Link) request(k keys, who string, kit *peerKit, closeOK func(context.Context) *AgentErr) *linkReq {
	l.mu.Lock()
	defer l.mu.Unlock()
	if r := l.reqs[k.room]; r != nil {
		if !r.stale(l.now()) && !r.endedHeld() {
			return r
		}
		delete(l.reqs, k.room)
	}
	if l.reqs == nil {
		l.reqs = map[string]*linkReq{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &linkReq{l: l, k: k, who: who, kit: kit, ctx: ctx, cancel: cancel, finished: make(chan struct{}), closed: make(chan struct{}),
		box: mailbox{wake: make(chan struct{}, 1)}, timers: map[string]*time.Timer{}, calls: map[int64]*linkCall{},
		st: "joining", changed: make(chan struct{}), closeOK: closeOK}
	l.reqs[k.room] = r
	go r.run()
	r.do(r.start)
	return r
}

// forget drops r once its end was told, or it left.
func (l *Link) forget(r *linkReq) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.reqs[r.k.room] == r {
		delete(l.reqs, r.k.room)
	}
}

// mailbox holds the closures for a request's loop.
type mailbox struct {
	mu     sync.Mutex
	q      []func()
	closed bool
	wake   chan struct{}
}

// linkReq is one link's request: the room, the peer and the phone, from the first connect_phone to the end.
type linkReq struct {
	l        *Link
	k        keys
	who      string
	kit      *peerKit
	ctx      context.Context
	cancel   context.CancelFunc
	finished chan struct{} // closed at the end
	closed   chan struct{} // closed once the end's goodbyes went out and the peer closed
	box      mailbox

	// The loop's own.
	ended        bool
	room         roomSide
	ice          []iceServer
	pageFp       string
	approved     bool // the person accepted this program
	seatApproved bool // the room's seat is approved: candidates may go
	pc           *webrtc.PeerConnection
	gen          int
	lastOffer    string
	lastAnswer   map[string]string
	cands        []map[string]any
	told         int
	ch           map[string]*webrtc.DataChannel
	opened       map[string]bool
	open         bool // the three channels are open
	live         bool // the page's phone came on these channels: calls may go
	pipe         *netPipe
	wisp         *netCarrier
	calls        map[int64]*linkCall // sent, waiting for their results
	queued       []*linkCall         // waiting for the channels
	nextCall     int64
	img          *imageIn
	timers       map[string]*time.Timer
	tickT        *time.Timer
	pingN        int64
	closeOK      func(context.Context) *AgentErr // non-nil: a phone this program opened
	closeW       *closeWait                      // its close_phone in flight

	mu      sync.Mutex
	st      string // guarded by mu: joining, waiting, connecting, ready, reconnecting, ended
	words   [2]string
	shown   bool // the words went out in an answer
	facts   phoneMsg
	row     string // the page's state for list_phones
	byeWhy  string // the page's bye, "" before it
	phone   *linkedPhone
	err     *AgentErr
	endedAt time.Time
	changed chan struct{} // closed at each change
}

// linkCall is one Phone.Call on the link.
type linkCall struct {
	id       int64
	tool     string
	args     json.RawMessage
	progress func(string)
	file     *packageFile
	done     chan answer
	sent     bool
	answered bool
	lostT    *time.Timer
	stopFile context.CancelFunc
}

// imageIn is a result's picture coming in binary parts.
type imageIn struct {
	call *linkCall // nil: a call no one waits for
	want int64
	data json.RawMessage
	buf  []byte
}

// do posts f to the loop; false once the request ended.
func (r *linkReq) do(f func()) bool {
	b := &r.box
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return false
	}
	b.q = append(b.q, f)
	b.mu.Unlock()
	select {
	case b.wake <- struct{}{}:
	default:
	}
	return true
}

func (r *linkReq) run() {
	b := &r.box
	for range b.wake {
		for {
			b.mu.Lock()
			q := b.q
			b.q = nil
			if len(q) == 0 && r.ended {
				b.closed = true
			}
			b.mu.Unlock()
			if len(q) == 0 {
				break
			}
			for _, f := range q {
				f()
			}
		}
		if r.ended {
			return
		}
	}
}

func (r *linkReq) over() bool { return r.ended }

func (r *linkReq) held() bool { return r.phone != nil }

func (r *linkReq) stale(now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.st == "ended" && now.Sub(r.endedAt) > r.l.times.keep
}

// endedHeld: the request ended after it held a phone, whose calls and handle told the end; connect_phone joins anew.
func (r *linkReq) endedHeld() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.st == "ended" && r.phone != nil
}

// setState changes the state the connect_phone calls see.
func (r *linkReq) setState(st string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.st != st {
		r.st = st
		r.notify()
	}
}

// notify wakes the waiting connect_phone calls; it needs r.mu.
func (r *linkReq) notify() {
	close(r.changed)
	r.changed = make(chan struct{})
}

func (r *linkReq) endErr() *AgentErr {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return r.err
	}
	return linkEnded()
}

// await answers connect_phone from the request's state: its end, ready with the phone, or waiting with the words.
func (r *linkReq) await(ctx context.Context, wait time.Duration, progress func(string)) (json.RawMessage, Phone, *AgentErr) {
	t := time.NewTimer(wait)
	defer t.Stop()
	said := ""
	for {
		r.mu.Lock()
		st, words, ph, err, changed := r.st, r.words, r.phone, r.err, r.changed
		first := words[0] != "" && !r.shown && ph == nil && err == nil
		if first {
			r.shown = true
		}
		r.mu.Unlock()
		switch {
		case err != nil:
			r.l.forget(r)
			return nil, nil, err
		case ph != nil:
			return r.readyData(), ph, nil
		case first:
			return waitingData(words), nil, nil
		}
		if text := progressText(st, words); text != said && progress != nil {
			said = text
			progress(text)
		}
		select {
		case <-changed:
		case <-t.C:
			if words[0] != "" {
				return waitingData(words), nil, nil
			}
			return nil, nil, agentErr("timeout", "the phone's tab did not answer in its room yet: call connect_phone again with the same link")
		case <-ctx.Done():
			return nil, nil, ended(ctx, "connect_phone was cancelled")
		}
	}
}

// running waits until an opened phone runs: its page's phone, then a state other than starting; or the request's end.
func (r *linkReq) running(ctx context.Context) (Phone, *AgentErr) {
	for {
		r.mu.Lock()
		ph, row, err, changed := r.phone, r.row, r.err, r.changed
		r.mu.Unlock()
		switch {
		case err != nil:
			return nil, err
		case ph != nil && row != "" && row != "starting":
			return ph, nil
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return nil, ended(ctx, "open_phone was cancelled")
		}
	}
}

func progressText(st string, words [2]string) string {
	switch st {
	case "waiting":
		return fmt.Sprintf("Waiting for the person's Accept (the words: %s %s)", words[0], words[1])
	case "connecting":
		return "The person accepted: connecting to the phone"
	}
	return "Joining the phone's room"
}

func waitingData(words [2]string) json.RawMessage {
	b, _ := json.Marshal(map[string]any{"state": "waiting", "words": words})
	return b
}

func (r *linkReq) readyData() json.RawMessage {
	r.mu.Lock()
	f, words := r.facts, r.words
	r.mu.Unlock()
	b, _ := json.Marshal(map[string]any{"state": "ready", "words": words, "name": f.Name, "android": f.Android, "lite": f.Lite, "screen": screenName(f.Screen)})
	return b
}

// screenName is a screen as open_phone names sizes: 1080p for 1080 × 1920.
func screenName(s screenSize) string { return fmt.Sprintf("%dp", min(s.W, s.H)) }

func (r *linkReq) start() {
	r.roomDial()
}

// finish ends the request: every call answers err, the peer, the room and the phone's internet close.
func (r *linkReq) finish(err *AgentErr) {
	if r.ended {
		return
	}
	r.ended = true
	r.closeEnd(err)
	for name := range r.timers {
		r.disarm(name)
	}
	r.stopTicks()
	sock := r.room.sock
	waitRoom := sock != nil && sock.c != nil
	r.roomClose()
	pc, ctl := r.pc, r.ch["ctl"]
	r.pc = nil
	r.closePeer()
	// The peer closes once ctl sent what it holds (a bye), and the room's socket once it wrote its last message.
	go func() {
		defer close(r.closed)
		until := time.Now().Add(r.l.times.flush)
		for time.Now().Before(until) && ((pc != nil && ctl != nil && ctl.BufferedAmount() > 0) || (waitRoom && !closedChan(sock.done))) {
			time.Sleep(5 * time.Millisecond)
		}
		if pc != nil {
			pc.Close()
		}
	}()
	for _, c := range r.calls {
		r.deliver(c, answer{err: err})
	}
	for _, c := range append([]*linkCall(nil), r.queued...) {
		r.deliver(c, answer{err: err})
	}
	r.mu.Lock()
	r.st, r.err, r.endedAt = "ended", err, r.l.now()
	ph := r.phone
	r.notify()
	r.mu.Unlock()
	close(r.finished)
	r.cancel()
	// A linked phone's handle answers its end until the AI connects again; an opened phone's tab is gone (no_phone).
	if ph != nil && r.l.drop != nil {
		var end *AgentErr
		if r.closeOK == nil {
			end = err
		}
		r.l.drop(ph, end)
	}
}

// leave says goodbye (bye on ctl and in the room) and ends the request; the channel closes once the goodbye went out.
func (r *linkReq) leave(why string) <-chan struct{} {
	r.do(func() {
		if !r.ended {
			r.ctl(byeMsg{"bye", why})
			r.roomSay(byeMsg{"bye", why})
			r.finish(agentErr("link_ended", "this program let go of the phone: a new connect_phone needs the person's Accept again"))
		}
	})
	return r.closed
}

func closedChan(c chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

func (r *linkReq) arm(name string, d time.Duration, f func()) {
	r.disarm(name)
	var t *time.Timer
	t = time.AfterFunc(d, func() {
		r.do(func() {
			if r.timers[name] == t {
				delete(r.timers, name)
				f()
			}
		})
	})
	r.timers[name] = t
}

func (r *linkReq) disarm(name string) {
	if t := r.timers[name]; t != nil {
		t.Stop()
		delete(r.timers, name)
	}
}

// fromRoom acts on one room message.
func (r *linkReq) fromRoom(m roomMsg) {
	switch m.T {
	case "joined":
		// A new seat: its own order from the commitment on.
		r.room.token, r.room.fresh, r.seatApproved = m.Token, false, false
		r.ice = m.ICE
		r.roomSay(map[string]string{"t": "commit", "c": r.k.commitOf(r.kit.fp)})
	case "rejoined":
		if m.ICE != nil {
			r.ice = m.ICE
		}
		r.tell()
	case "hello":
		fp := normFp(m.FP)
		if !r.k.verify("send\n"+fp, m.Mac) || (r.pageFp != "" && fp != r.pageFp) {
			r.unverified()
			return
		}
		r.pageFp = fp
		// The words wait for the page's offer: a page that holds another AI says hello to any joiner, then refuses it.
		r.roomSay(map[string]string{"t": "hello", "fp": r.kit.fp, "mac": r.k.helloMac("get", r.kit.fp, r.who), "who": r.who})
	case "sdp":
		r.offered(m)
	case "approved":
		r.seatApproved = true
		if !r.approved {
			r.approved = true
			r.setState("connecting")
			r.arm("noPath", r.l.times.noPath, r.noPath)
		}
		r.tell()
	case "cand":
		if c, ok := candOf(m.C); ok && r.seatApproved && r.pc != nil && c.Candidate != "" {
			r.pc.AddICECandidate(c)
		}
	case "refuse":
		// After ready the room's refuse is its drop, not the person's (a re-join that ran out): the room is joined again.
		// A page that holds another AI refuses busy.
		switch {
		case r.held():
		case m.Why == "busy":
			r.finish(firstRefusal(roomTaken))
		default:
			r.finish(refusedErr())
		}
	case "cancel":
		if !r.held() {
			if m.Why == "no-path" {
				r.finish(noPathErr())
			} else {
				r.finish(agentErr("link_ended", "the phone's tab stopped the request: call connect_phone again with the link"))
			}
		}
	case "bye":
		r.pageBye(m.Why)
	case "end":
		switch {
		case m.Why == "bye":
			r.pageBye("")
		case r.held() && m.Why == "freed":
			r.finish(agentErr("link_lost", "the phone let this program go after its link dropped: call connect_phone again with the link"))
		case r.held():
			// The room's drop: the socket's close brings the next join.
		case m.Why == "refused" || m.Why == "expired" || (m.Why == "freed" && !r.approved):
			r.finish(refusedErr())
		case m.Why == "freed":
			r.finish(noPathErr())
		default:
			r.finish(agentErr("link_ended", "the phone's room ended the request: call connect_phone again with the link"))
		}
	case "gone":
		r.tabGone()
		// The page's room socket went: a crashed tab answers no ctl ping, and the link counts as lost.
		if r.held() && r.live {
			r.pingN++
			r.ctl(numMsg{"ping", r.pingN})
			g := r.gen
			r.arm("gone", r.l.times.gone, func() { r.lost(g) })
		}
	}
}

func refusedErr() *AgentErr {
	return agentErr("refused", "the phone's owner refused this AI, or did not accept it within 10 minutes: ask your user")
}

func noPathErr() *AgentErr {
	return agentErr("no_path", "no connection to the phone opened within 30 s of the person's Accept: the two networks cannot connect directly, and wasmdroid has no relay for links. Try another network, or run the agent on the phone's computer")
}

func (r *linkReq) noPath() {
	if r.open {
		return
	}
	r.roomSay(map[string]string{"t": "cancel", "why": "no-path"})
	r.finish(noPathErr())
}

// pageBye: the page ended the link (its bye on ctl or in the room).
func (r *linkReq) pageBye(why string) {
	r.mu.Lock()
	r.byeWhy = why
	r.mu.Unlock()
	switch why {
	case "lost":
		r.finish(agentErr("link_lost", "the phone's link dropped and the phone let this program go: call connect_phone again with the link"))
	case "old":
		r.finish(oldErr())
	case "stop":
		r.finish(agentErr("link_ended", "the person pressed Stop and turned the phone's AI link off: ask your user to turn it on again and send the new link"))
	default:
		r.finish(agentErr("link_ended", "the phone's AI link ended (the person turned it off, or the tab closed): ask your user to turn the link on again and send the new link"))
	}
}

func oldErr() *AgentErr {
	return agentErr("program_old", "the phone's page is newer than this program: run the agent.sh (agent.ps1) command again for a newer one")
}

// unverified: the page's hello or offer did not check out (another page, or a changed message).
func (r *linkReq) unverified() {
	r.roomSay(map[string]string{"t": "cancel", "why": "unverified"})
	r.finish(agentErr("link_ended", "the phone's tab could not be checked: ask your user for a new link"))
}

// broken: a message this program does not take.
func (r *linkReq) broken(why string) {
	if c := r.ch["ctl"]; c != nil && r.opened["ctl"] {
		c.SendText(string(encodeWire(byeMsg{"bye", "broken"})))
		r.roomSay(byeMsg{"bye", "broken"})
	} else {
		r.roomSay(map[string]string{"t": "cancel", "why": "broken"})
	}
	r.finish(agentErr("link_ended", "the link to the phone broke (%s): call connect_phone again with the link", why))
}

// offered answers the page's offer, checked: its MAC, one sha-256 fingerprint (the hello's) and no address.
func (r *linkReq) offered(m roomMsg) {
	if m.Kind != "offer" || r.pageFp == "" {
		r.broken("an offer before the page's hello")
		return
	}
	if !r.k.verify(sdpText("offer", m.SDP, ""), m.Mac) || sdpFingerprint(m.SDP) != r.pageFp || sdpRefusal(m.SDP) != "" {
		r.unverified()
		return
	}
	if m.SDP == r.lastOffer {
		// The same offer again (a side came back): the same answer and candidates, while its peer lasts.
		if r.pc != nil && r.lastAnswer != nil {
			r.roomSay(r.lastAnswer)
			if r.seatApproved {
				for i := 0; i < r.told; i++ {
					r.roomSay(map[string]any{"t": "cand", "c": r.cands[i]})
				}
			}
		}
		return
	}
	// A held phone's calls on the replaced peer get their lost timers, as when the program saw the drop itself.
	if r.held() {
		for _, c := range r.calls {
			r.armCallLost(c)
		}
	}
	r.closePeer()
	g := r.gen
	pc, err := r.kit.api.NewPeerConnection(webrtc.Configuration{Certificates: []webrtc.Certificate{r.kit.cert}, ICEServers: iceServers(r.ice)})
	if err != nil {
		r.broken("no peer")
		return
	}
	r.pc, r.lastOffer, r.lastAnswer, r.cands, r.told = pc, m.SDP, nil, nil, 0
	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		j := candJSON(c)
		r.do(func() {
			if g == r.gen && !r.ended {
				r.cands = append(r.cands, j)
				r.tell()
			}
		})
	})
	pc.OnConnectionStateChange(func(s webrtc.PeerConnectionState) { r.do(func() { r.peerState(g, s) }) })
	pc.OnDataChannel(func(dc *webrtc.DataChannel) { r.attach(g, dc) })
	if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: sdpWithoutAddresses(m.SDP)}); err != nil {
		r.broken("an offer pion does not take")
		return
	}
	ans, err := pc.CreateAnswer(nil)
	if err == nil {
		err = pc.SetLocalDescription(ans)
	}
	if err != nil {
		r.broken("no answer")
		return
	}
	a2 := sdpWithoutAddresses(ans.SDP)
	r.lastAnswer = map[string]string{"t": "sdp", "kind": "answer", "sdp": a2, "mac": r.k.sdpMac("answer", a2, m.SDP)}
	r.roomSay(r.lastAnswer)
	r.tell()
	// The page offers only to a joiner it took, with its card up: now the words go to the AI.
	if !r.held() {
		r.mu.Lock()
		r.words = r.k.checkWords(r.pageFp, r.kit.fp)
		if r.st == "joining" {
			r.st = "waiting"
		}
		r.notify()
		r.mu.Unlock()
	}
}

// tell sends the candidates not sent yet: only once the seat is approved, after the answer, while the room is up.
func (r *linkReq) tell() {
	if !r.seatApproved || r.lastAnswer == nil || !r.room.up {
		return
	}
	for r.told < len(r.cands) {
		r.roomSay(map[string]any{"t": "cand", "c": r.cands[r.told]})
		r.told++
	}
}

func (r *linkReq) peerState(g int, s webrtc.PeerConnectionState) {
	if g != r.gen || r.ended {
		return
	}
	switch s {
	case webrtc.PeerConnectionStateFailed, webrtc.PeerConnectionStateClosed:
		r.lost(g)
	case webrtc.PeerConnectionStateDisconnected:
		r.arm("unstable", r.l.times.unstable, func() { r.lost(g) })
	default:
		r.disarm("unstable")
	}
}

// attach takes one of the page's channels (on pion's goroutine, so no message is missed).
func (r *linkReq) attach(g int, dc *webrtc.DataChannel) {
	label := dc.Label()
	var pipe *netPipe
	if label == "net" {
		pipe = newNetPipe(dc)
		dc.OnMessage(func(m webrtc.DataChannelMessage) { pipe.take(m.Data) })
	} else {
		dc.OnMessage(func(m webrtc.DataChannelMessage) { r.do(func() { r.chMsg(g, label, m) }) })
	}
	dc.OnOpen(func() { r.do(func() { r.chOpen(g, label) }) })
	dc.OnClose(func() { r.do(func() { r.lost(g) }) })
	if !r.do(func() { r.chNew(g, label, dc, pipe) }) {
		dc.Close()
	}
}

func (r *linkReq) chNew(g int, label string, dc *webrtc.DataChannel, pipe *netPipe) {
	if g != r.gen || r.ended || (label != "ctl" && label != "net" && label != "file") || r.ch[label] != nil {
		dc.Close()
		if pipe != nil {
			pipe.close()
		}
		return
	}
	// A channel before Accept came from no path this side gave.
	if !r.approved {
		r.unverified()
		return
	}
	r.ch[label] = dc
	if pipe != nil {
		r.pipe = pipe
	}
}

func (r *linkReq) chOpen(g int, label string) {
	if g != r.gen || r.ended || r.ch[label] == nil {
		return
	}
	r.opened[label] = true
	if r.open || !r.opened["ctl"] || !r.opened["net"] || !r.opened["file"] {
		return
	}
	if sctp := r.pc.SCTP(); sctp == nil || sctp.GetCapabilities().MaxMessageSize < messageMin {
		r.broken("its messages are too small for a Wisp packet")
		return
	}
	r.open = true
	r.disarm("noPath")
	r.ctl(helloMsg{"hello", wireV})
}

func (r *linkReq) chMsg(g int, label string, m webrtc.DataChannelMessage) {
	if g != r.gen || r.ended {
		return
	}
	if label == "file" {
		r.broken("a message on file")
		return
	}
	if !m.IsString {
		r.imagePart(m.Data)
		return
	}
	if r.img != nil {
		r.broken("a message inside a picture")
		return
	}
	msg, err := decodeFromPage(m.Data)
	if err != nil {
		r.broken("a message it does not read")
		return
	}
	switch msg := msg.(type) {
	case phoneMsg:
		r.phoneIn(msg)
	case stateMsg:
		r.mu.Lock()
		r.row = msg.State
		r.notify()
		r.mu.Unlock()
	case resultMsg:
		r.result(msg)
	case progressMsg:
		if c := r.calls[msg.Call]; c != nil && c.progress != nil {
			c.progress(msg.Text)
		}
	case numMsg:
		if msg.T == "ping" {
			r.ctl(numMsg{"pong", msg.N})
		} else if msg.N == r.pingN {
			r.disarm("gone")
		}
	case bareMsg:
		switch msg.T {
		case "net-open":
			r.netOpen()
		case "net-close":
			r.netClose()
		case "left-open":
			r.leftOpen()
		}
	case closedMsg:
		r.closedIn(msg.Saved)
	case byeMsg:
		r.pageBye(msg.Why)
	}
}

// phoneIn: the page's facts after this program's hello; connect_phone answers ready.
func (r *linkReq) phoneIn(m phoneMsg) {
	if m.V > wireV {
		r.ctl(byeMsg{"bye", "old"})
		r.roomSay(byeMsg{"bye", "old"})
		r.finish(oldErr())
		return
	}
	r.live = true
	r.disarm("letGo")
	r.mu.Lock()
	r.facts = m
	if r.phone == nil {
		r.phone = &linkedPhone{r: r}
	}
	// A person's phone runs; an opened phone runs once its page's state says so (it may still be starting).
	if r.row == "" && r.closeOK == nil {
		r.row = "ready"
	}
	r.st = "ready"
	r.notify()
	r.mu.Unlock()
	queued := r.queued
	r.queued = nil
	for _, c := range queued {
		r.sendCall(c)
	}
	if len(r.calls) > 0 {
		r.startTicks()
	}
}

// lost: the channels of peer g closed or failed. A held phone waits for the page's new offer.
func (r *linkReq) lost(g int) {
	if g != r.gen || r.ended {
		return
	}
	r.tabGone()
	r.closePeer()
	if !r.held() {
		if r.approved && r.timers["noPath"] == nil {
			r.arm("noPath", r.l.times.noPath, r.noPath)
		}
		return
	}
	r.setState("reconnecting")
	for _, c := range r.calls {
		r.armCallLost(c)
	}
	if r.timers["letGo"] == nil {
		r.arm("letGo", r.l.times.letGo, func() {
			r.roomSay(byeMsg{"bye", "lost"})
			r.finish(agentErr("link_lost", "the link to the phone dropped and did not come back within a minute: call connect_phone again with the link"))
		})
	}
}

// closePeer ends the current peer and its channels; their late events find another generation.
func (r *linkReq) closePeer() {
	r.gen++
	if pc := r.pc; pc != nil {
		r.pc = nil
		go pc.Close()
	}
	r.ch, r.opened, r.open, r.live, r.img = map[string]*webrtc.DataChannel{}, map[string]bool{}, false, false, nil
	if r.wisp != nil {
		r.wisp.Close()
		r.wisp = nil
	}
	if r.pipe != nil {
		r.pipe.close()
		r.pipe = nil
	}
	r.disarm("gone")
	r.disarm("unstable")
	r.stopTicks()
}

// ctl sends one message on ctl, while it is open.
func (r *linkReq) ctl(m any) {
	if c := r.ch["ctl"]; c != nil && r.open {
		c.SendText(string(encodeWire(m)))
	}
}

// netOpen starts a fresh Wisp session on net (the page's worker opened its transport); the one before ends.
func (r *linkReq) netOpen() {
	if r.pipe == nil {
		return
	}
	r.netClose()
	r.pipe.drain()
	c := r.pipe.session()
	r.wisp = c
	go func() {
		serveWisp(r.ctx, c, r.l.refuse)
		// A session that ended by itself, not by net-close or another net-open, tells the page.
		r.do(func() {
			if r.wisp == c {
				r.wisp = nil
				r.ctl(bareMsg{"net-closed"})
			}
		})
	}()
}

func (r *linkReq) netClose() {
	if c := r.wisp; c != nil {
		r.wisp = nil
		c.Close()
	}
}

// startCall takes a call: sent at once while the phone is live, else it waits for the channels within lost.
func (r *linkReq) startCall(c *linkCall) {
	if r.ended {
		c.done <- answer{err: r.endErr()}
		return
	}
	r.nextCall++
	c.id = r.nextCall
	if r.live {
		r.sendCall(c)
		return
	}
	r.queued = append(r.queued, c)
	r.armCallLost(c)
}

func (r *linkReq) sendCall(c *linkCall) {
	if c.lostT != nil {
		c.lostT.Stop()
		c.lostT = nil
	}
	r.ctl(callMsg{"call", c.id, c.tool, c.args})
	c.sent = true
	r.calls[c.id] = c
	r.startTicks()
	if c.file == nil {
		return
	}
	fdc := r.ch["file"]
	fctx, stop := context.WithCancel(r.ctx)
	c.stopFile = stop
	go func() {
		err := sendFile(fctx, fdc, c.id, c.file)
		if err != nil && fctx.Err() == nil && errors.Is(err, errFileChanged) {
			r.do(func() {
				r.ctl(cancelMsg{"cancel", c.id})
				r.deliver(c, answer{err: fileRefused("the file changed while it was sent")})
			})
		}
	}()
}

func (r *linkReq) armCallLost(c *linkCall) {
	if c.lostT != nil || c.answered {
		return
	}
	c.lostT = time.AfterFunc(r.l.times.lost, func() { r.do(func() { r.callLost(c) }) })
}

func (r *linkReq) callLost(c *linkCall) {
	if c.answered {
		return
	}
	if c.sent && r.live {
		r.ctl(cancelMsg{"cancel", c.id})
	}
	r.deliver(c, answer{err: agentErr("link_lost", "the link to the phone dropped and did not come back within 30 s: call connect_phone again with the link")})
}

// cancelCall: the client cancelled the call, or its 55 s ran out; the page is told.
func (r *linkReq) cancelCall(c *linkCall) {
	if c.answered {
		return
	}
	if c.sent && r.live {
		r.ctl(cancelMsg{"cancel", c.id})
	}
	r.deliver(c, answer{err: agentErr("timeout", "the call was cancelled")})
}

func (r *linkReq) deliver(c *linkCall, a answer) {
	if c.answered {
		return
	}
	c.answered = true
	if c.lostT != nil {
		c.lostT.Stop()
	}
	if c.stopFile != nil {
		c.stopFile()
	}
	delete(r.calls, c.id)
	for i, q := range r.queued {
		if q == c {
			r.queued = append(r.queued[:i:i], r.queued[i+1:]...)
			break
		}
	}
	c.done <- a
	if len(r.calls) == 0 {
		r.stopTicks()
	}
}

func (r *linkReq) result(m resultMsg) {
	c := r.calls[m.Call] // nil for a call no one waits for any more
	switch {
	case m.Image != nil:
		if m.Image.Bytes > imageMax {
			r.broken("a picture over 64 MiB")
			return
		}
		r.img = &imageIn{call: c, want: m.Image.Bytes, data: m.Data}
	case c == nil:
	case m.OK:
		r.deliver(c, answer{data: m.Data})
	default:
		r.deliver(c, answer{err: &AgentErr{Code: m.Error.Code, Text: m.Error.Text, Data: m.Error.Data}})
	}
}

// imagePart: a picture's bytes after its result, at most partMax a message.
func (r *linkReq) imagePart(b []byte) {
	im := r.img
	if im == nil || len(b) > partMax || int64(len(im.buf)+len(b)) > im.want {
		r.broken("binary data that is no picture's")
		return
	}
	im.buf = append(im.buf, b...)
	if int64(len(im.buf)) < im.want {
		return
	}
	r.img = nil
	if im.call != nil {
		r.deliver(im.call, answer{data: im.data, image: im.buf})
	}
}

// startTicks: a tick on ctl every tickEvery while a call is in flight (the page's waits run on it in a hidden tab).
func (r *linkReq) startTicks() {
	if r.tickT != nil || len(r.calls) == 0 || !r.live {
		return
	}
	var t *time.Timer
	t = time.AfterFunc(tickEvery, func() {
		r.do(func() {
			if r.tickT != t {
				return
			}
			r.tickT = nil
			if len(r.calls) > 0 && r.live {
				r.ctl(bareMsg{"tick"})
				r.startTicks()
			}
		})
	})
	r.tickT = t
}

func (r *linkReq) stopTicks() {
	if r.tickT != nil {
		r.tickT.Stop()
		r.tickT = nil
	}
}

// linkedPhone is a person's phone this program holds by its link.
type linkedPhone struct{ r *linkReq }

func (p *linkedPhone) Call(ctx context.Context, tool string, args json.RawMessage, progress func(string)) (json.RawMessage, []byte, *AgentErr) {
	r := p.r
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}
	c := &linkCall{tool: tool, args: args, progress: progress, done: make(chan answer, 1)}
	if tool == "install_app" {
		var a struct {
			Path string  `json:"path"`
			Step *string `json:"step"`
		}
		json.Unmarshal(args, &a)
		pkg, err := openPackage(a.Path)
		if err != nil {
			return nil, nil, err
		}
		defer pkg.Close()
		wa := pkg.args()
		if a.Step != nil {
			wa["step"] = *a.Step
		}
		c.file, c.args = pkg, encodeWire(wa)
	}
	if !r.do(func() { r.startCall(c) }) {
		return nil, nil, r.endErr()
	}
	var tooSlow <-chan time.Time
	if dl, ok := ctx.Deadline(); ok && c.file != nil {
		t := time.NewTimer(time.Until(dl) - fileMargin)
		defer t.Stop()
		tooSlow = t.C
	}
	for {
		select {
		case a := <-c.done:
			return a.data, a.image, a.err
		case <-r.finished:
			select {
			case a := <-c.done:
				return a.data, a.image, a.err
			default:
				return nil, nil, r.endErr()
			}
		case <-tooSlow:
			tooSlow = nil
			if c.file.sent.Load() < c.file.size {
				r.do(func() { r.cancelCall(c) })
				return nil, nil, c.file.tooSlow()
			}
		case <-ctx.Done():
			r.do(func() { r.cancelCall(c) })
			return nil, nil, ended(ctx, "the phone did not answer within 55 s: call again")
		}
	}
}

// Close lets go of the phone: the person's tab stays, and a new connect_phone needs their Accept again.
func (p *linkedPhone) Close(ctx context.Context, save bool) (json.RawMessage, *AgentErr) {
	if p.r.closeOK != nil {
		return p.r.closeOpened(ctx, save)
	}
	select {
	case <-p.r.leave("left"):
	case <-ctx.Done():
	}
	p.r.l.forget(p.r)
	return json.RawMessage(`{"saved":false,"tab":"kept"}`), nil
}

func (p *linkedPhone) Row() PhoneRow {
	r := p.r
	r.mu.Lock()
	defer r.mu.Unlock()
	state := r.row
	if r.st == "reconnecting" {
		state = "reconnecting"
	}
	via := "link"
	if r.closeOK != nil {
		via = "opened"
	}
	return PhoneRow{Name: r.facts.Name, Android: r.facts.Android, Screen: screenName(r.facts.Screen), State: state, Via: via, Lite: r.facts.Lite, CPUs: 4}
}

// closeWait is close_phone of an opened phone in flight: the page's closed, then the end of its tab.
type closeWait struct {
	done        chan closeResult
	saved, have bool // the page's closed came, with saved
	gone, over  bool // the tab's room or channels ended; the answer went
}

type closeResult struct {
	saved bool
	tab   string
	err   *AgentErr
}

// closeOpened is close_phone of an opened phone: ctl close, then closed and the tab's end. The tab is closed
// when its room's gone or its channels' close came within the settle time after closed, left open when the page said
// left-open or nothing came.
func (r *linkReq) closeOpened(ctx context.Context, save bool) (json.RawMessage, *AgentErr) {
	if err := r.closeOK(ctx); err != nil {
		return nil, err
	}
	cw := &closeWait{done: make(chan closeResult, 1)}
	if !r.do(func() {
		if r.closeW != nil {
			cw.done <- closeResult{err: agentErr("timeout", "this phone is closing already: call close_phone again")}
			return
		}
		if !r.open || r.ch["ctl"] == nil {
			cw.done <- closeResult{err: agentErr("link_lost", "the phone's link is down: call close_phone again in a moment")}
			return
		}
		r.closeW = cw
		r.ctl(closeMsg{"close", save})
	}) {
		return nil, r.endErr()
	}
	var res closeResult
	select {
	case res = <-cw.done:
	case <-ctx.Done():
		return nil, ended(ctx, "the phone did not answer the close within 55 s: call close_phone again")
	}
	if res.err != nil {
		return nil, res.err
	}
	select {
	case <-r.leave("left"):
	case <-ctx.Done():
	}
	r.l.forget(r)
	b, _ := json.Marshal(map[string]any{"saved": res.saved, "tab": res.tab})
	return b, nil
}

func (r *linkReq) closeFinish(res closeResult) {
	if cw := r.closeW; cw != nil && !cw.over {
		cw.over = true
		r.disarm("settle")
		cw.done <- res
	}
}

func (r *linkReq) closedIn(saved bool) {
	cw := r.closeW
	if cw == nil || cw.have {
		return
	}
	cw.have, cw.saved = true, saved
	if cw.gone {
		r.closeFinish(closeResult{saved: saved, tab: "closed"})
		return
	}
	r.arm("settle", r.l.times.settle, func() { r.closeFinish(closeResult{saved: saved, tab: "left open"}) })
}

func (r *linkReq) leftOpen() {
	if cw := r.closeW; cw != nil && cw.have {
		r.closeFinish(closeResult{saved: cw.saved, tab: "left open"})
	}
}

// tabGone: the tab's room socket or its channels ended.
func (r *linkReq) tabGone() {
	cw := r.closeW
	if cw == nil || cw.over || cw.gone {
		return
	}
	cw.gone = true
	if cw.have {
		r.closeFinish(closeResult{saved: cw.saved, tab: "closed"})
		return
	}
	r.arm("settle", r.l.times.settle, func() { r.closeFinish(closeResult{tab: "closed"}) })
}

// closeEnd: the request ended while a close waited.
func (r *linkReq) closeEnd(err *AgentErr) {
	if cw := r.closeW; cw != nil && !cw.over {
		if cw.have {
			r.closeFinish(closeResult{saved: cw.saved, tab: "closed"})
		} else {
			r.closeFinish(closeResult{err: err})
		}
	}
}
