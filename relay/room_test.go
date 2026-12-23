// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// testRoom is link-room.mjs's Link over httptest and coder/websocket, written from the message list in its header: one
// page seat and one agent seat, the phases, the queues of a gone side, the closes 4404, 4409 and 4429, the comeback with
// back=1 and the seat's token, and no ICE servers (as serve-local's). Its timers are short.
type testRoom struct {
	t      *testing.T
	srv    *httptest.Server
	binary bool          // frames as serve-local sends them (the Worker's are text)
	setup  time.Duration // LINK_SETUP_MS
	seat   time.Duration // SEAT_MS

	mu      sync.Mutex
	links   map[string]*testRoomLink
	headers []http.Header // each agent connect's headers
	said    []string      // "<side> <t>" of each client message, in order
	agents  int           // agent connects
}

type testRoomLink struct {
	phase       string // open, joined, approved
	page, agent *testSeat
	committed   bool
	hellos      map[string]bool
	joins       []time.Time
	setupT      *time.Timer
}

type testSeat struct {
	side, token string
	sock        *testSock // nil while the side is away
	queue       []map[string]any
	awayT       *time.Timer
}

type testSock struct {
	c    *websocket.Conn
	seat *testSeat // nil once the room let it go
	link *testRoomLink
	id   string
}

var roomIDRe = regexp.MustCompile(`^[0-9a-f]{32}$`)

// The messages that wait in a gone side's queue.
var roomControl = []string{"joined", "commit", "hello", "approved", "cancel", "bye"}

func newTestRoom(t *testing.T) *testRoom {
	t.Helper()
	rm := &testRoom{t: t, setup: 10 * time.Minute, seat: time.Minute, links: map[string]*testRoomLink{}}
	rm.srv = httptest.NewServer(rm)
	t.Cleanup(func() {
		rm.deploy()
		rm.srv.Close()
	})
	return rm
}

func (rm *testRoom) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	id, ok := strings.CutPrefix(req.URL.Path, "/link/")
	q := req.URL.Query()
	side := q.Get("side")
	switch {
	case !ok || !roomIDRe.MatchString(id):
		http.NotFound(w, req)
		return
	case side != "page" && side != "agent":
		http.Error(w, "bad side", http.StatusBadRequest)
		return
	case side == "agent" && req.Header.Get("Origin") != "":
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if side == "agent" {
		rm.mu.Lock()
		rm.headers = append(rm.headers, req.Header.Clone())
		rm.agents++
		rm.mu.Unlock()
	}
	c, err := websocket.Accept(w, req, &websocket.AcceptOptions{InsecureSkipVerify: true, CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return
	}
	s := &testSock{c: c, id: id}
	rm.mu.Lock()
	rm.connect(s, id, side, q.Get("back") == "1", q.Get("token"))
	rm.mu.Unlock()
	for {
		_, b, err := c.Read(context.Background())
		rm.mu.Lock()
		if err != nil {
			rm.gone(s)
			rm.mu.Unlock()
			return
		}
		rm.message(s, b)
		rm.mu.Unlock()
	}
}

func roomToken() string {
	b := make([]byte, 16)
	rand.Read(b)
	return b64u.EncodeToString(b)
}

func (rm *testRoom) put(s *testSock, m map[string]any) {
	b, _ := json.Marshal(m)
	typ := websocket.MessageText
	if rm.binary {
		typ = websocket.MessageBinary
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s.c.Write(ctx, typ, b)
}

func shut(s *testSock, code websocket.StatusCode, why string) {
	s.seat = nil
	go s.c.Close(code, why)
}

func (l *testRoomLink) seatOf(side string) *testSeat {
	if side == "page" {
		return l.page
	}
	return l.agent
}

func other(side string) string {
	if side == "page" {
		return "agent"
	}
	return "page"
}

// connect is the room's Link.connect: a page opens, an agent joins an open room, back=1 comes back to its seat.
func (rm *testRoom) connect(s *testSock, id, side string, back bool, token string) {
	l := rm.links[id]
	if back {
		var seat *testSeat
		if l != nil {
			seat = l.seatOf(side)
		}
		switch {
		case seat != nil && seat.token == token:
			rm.rejoin(l, seat, s)
		case seat != nil:
			shut(s, roomTaken, "taken")
		default:
			shut(s, roomNoRoom, "no room")
		}
		return
	}
	if side == "page" {
		if l != nil {
			shut(s, roomTaken, "taken")
			return
		}
		l = &testRoomLink{phase: "open", hellos: map[string]bool{}}
		l.page = &testSeat{side: "page", token: roomToken(), sock: s}
		s.seat, s.link = l.page, l
		rm.links[id] = l
		rm.put(s, map[string]any{"t": "open", "token": l.page.token})
		return
	}
	if l == nil {
		shut(s, roomNoRoom, "no room")
		return
	}
	if l.agent != nil {
		shut(s, roomTaken, "taken")
		return
	}
	now := time.Now()
	l.joins = slices.DeleteFunc(l.joins, func(t time.Time) bool { return now.Sub(t) >= time.Minute })
	if len(l.joins) >= 6 {
		shut(s, roomTooMany, "too many")
		return
	}
	l.joins = append(l.joins, now)
	l.phase, l.committed, l.hellos = "joined", false, map[string]bool{}
	l.agent = &testSeat{side: "agent", token: roomToken(), sock: s}
	s.seat, s.link = l.agent, l
	rm.arm(&l.setupT, rm.setup, l, func() {
		// The setup ran out: the agent is refused, the page hears gone.
		rm.letAgentGo(l, []map[string]any{{"t": "refuse", "why": "expired"}}, "expired", map[string]any{"t": "gone"})
	})
	rm.put(s, map[string]any{"t": "joined", "ice": []any{}, "token": l.agent.token})
	rm.deliver(l, "page", map[string]any{"t": "joined", "ice": []any{}})
}

func (rm *testRoom) rejoin(l *testRoomLink, seat *testSeat, s *testSock) {
	if seat.sock != nil {
		shut(seat.sock, 4000, "replaced")
	}
	if seat.awayT != nil {
		seat.awayT.Stop()
		seat.awayT = nil
	}
	seat.sock, s.seat, s.link = s, seat, l
	if l.phase == "open" {
		rm.put(s, map[string]any{"t": "rejoined"})
	} else {
		rm.put(s, map[string]any{"t": "rejoined", "ice": []any{}})
	}
	for _, m := range seat.queue {
		rm.put(s, m)
	}
	seat.queue = nil
	if o := l.seatOf(other(seat.side)); o != nil && o.sock == nil {
		rm.put(s, map[string]any{"t": "gone"})
	}
	rm.deliver(l, other(seat.side), map[string]any{"t": "back"})
}

// arm runs f under the room's lock after d, unless the link ended.
func (rm *testRoom) arm(t **time.Timer, d time.Duration, l *testRoomLink, f func()) {
	if *t != nil {
		(*t).Stop()
	}
	var mine *time.Timer
	mine = time.AfterFunc(d, func() {
		rm.mu.Lock()
		defer rm.mu.Unlock()
		if *t == mine {
			*t = nil
			f()
		}
	})
	*t = mine
}

func (rm *testRoom) gone(s *testSock) {
	seat, l := s.seat, s.link
	if seat == nil || seat.sock != s {
		return
	}
	seat.sock = nil
	rm.deliver(l, other(seat.side), map[string]any{"t": "gone"})
	rm.arm(&seat.awayT, rm.seat, l, func() {
		if seat.side == "page" {
			rm.end(l, "gone", nil)
		} else if l.agent == seat {
			rm.letAgentGo(l, nil, "gone", nil)
		}
	})
}

func (rm *testRoom) message(s *testSock, b []byte) {
	seat, l := s.seat, s.link
	if seat == nil {
		shut(s, roomNoRoom, "no room")
		return
	}
	var m map[string]any
	if json.Unmarshal(b, &m) != nil || len(b) > 64<<10 {
		m = map[string]any{}
	}
	t, _ := m["t"].(string)
	rm.said = append(rm.said, seat.side+" "+t)
	if t == "ping" {
		rm.put(s, map[string]any{"t": "pong"})
		return
	}
	if rm.handle(l, seat.side, m) != "bad" {
		return
	}
	if seat.side == "page" {
		rm.end(l, "broken", nil)
	} else {
		rm.letAgentGo(l, nil, "broken", map[string]any{"t": "cancel", "why": "broken"})
	}
}

func textOf(v any) (string, bool) { s, ok := v.(string); return s, ok }

// handle is the room's #handle: "ok", "skip" (a page message out of its phase) or "bad".
func (rm *testRoom) handle(l *testRoomLink, side string, m map[string]any) string {
	page := side == "page"
	skip := "bad"
	if page {
		skip = "skip"
	}
	switch m["t"] {
	case "commit":
		c, ok := textOf(m["c"])
		if page || !ok || len(c) > 128 || l.phase != "joined" || l.committed {
			return "bad"
		}
		l.committed = true
		rm.deliver(l, "page", map[string]any{"t": "commit", "c": c})
	case "hello":
		fp, ok1 := textOf(m["fp"])
		mac, ok2 := textOf(m["mac"])
		who, ok3 := textOf(m["who"])
		if !ok1 || !ok2 || (!page && (!ok3 || len(who) > 256 || strings.ContainsFunc(who, func(r rune) bool { return r < 0x20 || (r >= 0x7f && r <= 0x9f) }))) {
			return "bad"
		}
		if l.phase != "joined" || l.hellos[side] {
			return skip
		}
		l.hellos[side] = true
		h := map[string]any{"t": "hello", "fp": fp, "mac": mac}
		if !page {
			h["who"] = who
		}
		rm.deliver(l, other(side), h)
	case "sdp":
		kind, _ := textOf(m["kind"])
		sdp, ok1 := textOf(m["sdp"])
		mac, ok2 := textOf(m["mac"])
		want := "answer"
		if page {
			want = "offer"
		}
		if kind != want || !ok1 || sdpRefusal(sdp) != "" || !ok2 || len(mac) > 64 {
			return "bad"
		}
		if l.phase != "joined" && l.phase != "approved" {
			return skip
		}
		rm.deliver(l, other(side), map[string]any{"t": "sdp", "kind": kind, "sdp": sdp, "mac": mac})
	case "approve":
		if !page {
			return "bad"
		}
		if l.phase != "joined" || len(l.hellos) != 2 {
			return "skip"
		}
		l.phase = "approved"
		if l.setupT != nil {
			l.setupT.Stop()
			l.setupT = nil
		}
		rm.deliver(l, "agent", map[string]any{"t": "approved"})
	case "cand":
		if l.phase != "approved" {
			return skip
		}
		rm.deliver(l, other(side), map[string]any{"t": "cand", "c": m["c"]})
	case "refuse":
		why, ok := textOf(m["why"])
		if !page || !ok {
			return "bad"
		}
		if l.agent == nil {
			return "skip"
		}
		rm.letAgentGo(l, []map[string]any{{"t": "refuse", "why": why}}, "refused", nil)
	case "cancel":
		note := map[string]any{"t": "cancel"}
		if w, ok := textOf(m["why"]); ok && slices.Contains([]string{"no-path", "unverified", "stalled", "broken"}, w) {
			note["why"] = w
		}
		switch {
		case !page:
			rm.letAgentGo(l, nil, "cancelled", note)
		case l.agent == nil:
			return "skip"
		default:
			rm.letAgentGo(l, []map[string]any{note}, "cancelled", nil)
		}
	case "bye":
		why, ok := textOf(m["why"])
		if !ok {
			return "bad"
		}
		note := map[string]any{"t": "bye", "why": why}
		if page {
			rm.end(l, "bye", []map[string]any{note})
		} else {
			rm.letAgentGo(l, nil, "bye", note)
		}
	case "free":
		if !page {
			return "bad"
		}
		if l.agent == nil {
			return "skip"
		}
		rm.letAgentGo(l, nil, "freed", nil)
	default:
		return "bad"
	}
	return "ok"
}

// letAgentGo frees the agent seat: the agent gets msgs and its end, the page toPage.
func (rm *testRoom) letAgentGo(l *testRoomLink, msgs []map[string]any, why string, toPage map[string]any) {
	a := l.agent
	if a == nil {
		return
	}
	if a.sock != nil {
		for _, m := range append(msgs, map[string]any{"t": "end", "why": why}) {
			rm.put(a.sock, m)
		}
		shut(a.sock, websocket.StatusNormalClosure, why)
	}
	for _, t := range []**time.Timer{&l.setupT, &a.awayT} {
		if *t != nil {
			(*t).Stop()
			*t = nil
		}
	}
	l.phase, l.agent, l.committed, l.hellos = "open", nil, false, map[string]bool{}
	if toPage != nil {
		rm.deliver(l, "page", toPage)
	}
}

// end ends the room: the agent gets toAgent and the end, the page the end.
func (rm *testRoom) end(l *testRoomLink, why string, toAgent []map[string]any) {
	if a := l.agent; a != nil && a.sock != nil {
		for _, m := range append(toAgent, map[string]any{"t": "end", "why": why}) {
			rm.put(a.sock, m)
		}
		shut(a.sock, websocket.StatusNormalClosure, why)
	}
	if p := l.page; p.sock != nil {
		rm.put(p.sock, map[string]any{"t": "end", "why": why})
		shut(p.sock, websocket.StatusNormalClosure, why)
	}
	for id, x := range rm.links {
		if x == l {
			delete(rm.links, id)
		}
	}
}

func (rm *testRoom) deliver(l *testRoomLink, side string, m map[string]any) {
	seat := l.seatOf(side)
	if seat == nil {
		return
	}
	if seat.sock != nil {
		rm.put(seat.sock, m)
		return
	}
	if t, _ := m["t"].(string); slices.Contains(roomControl, t) {
		seat.queue = append(seat.queue, m)
	}
}

// deploy loses every room, as a Worker deploy does: each socket drops without a close.
func (rm *testRoom) deploy() {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	for id, l := range rm.links {
		for _, seat := range []*testSeat{l.page, l.agent} {
			if seat != nil && seat.sock != nil {
				seat.sock.seat = nil
				seat.sock.c.CloseNow()
			}
		}
		delete(rm.links, id)
	}
}

// dropAgent drops the agent's socket without a close, as a network does.
func (rm *testRoom) dropAgent(id string) {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	if l := rm.links[id]; l != nil && l.agent != nil && l.agent.sock != nil {
		l.agent.sock.c.CloseNow()
	}
}

// expireAgent is the room's setup running out for a seated agent.
func (rm *testRoom) expireAgent(id string) {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	if l := rm.links[id]; l != nil {
		rm.letAgentGo(l, []map[string]any{{"t": "refuse", "why": "expired"}}, "expired", map[string]any{"t": "gone"})
	}
}

// saidBy is what one side sent, by type, in order.
func (rm *testRoom) saidBy(side string) []string {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	var out []string
	for _, s := range rm.said {
		if t, ok := strings.CutPrefix(s, side+" "); ok {
			out = append(out, t)
		}
	}
	return out
}

func (rm *testRoom) agentConnects() int {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	return rm.agents
}

// The program's dial: no Origin header, and its own User-Agent.
func TestRoomDialHasNoOriginAndItsUserAgent(t *testing.T) {
	rm := newTestRoom(t)
	pg := newTestPage(t, rm, testSecret)
	pg.autoAccept = true
	l := testLink(rm)
	connectReady(t, l, pg)
	rm.mu.Lock()
	h := rm.headers[0]
	rm.mu.Unlock()
	if _, ok := h["Origin"]; ok {
		t.Errorf("an Origin header: %q", h.Values("Origin"))
	}
	if ua := h.Get("User-Agent"); ua != "wasmdroid-mcp/"+relayVersion {
		t.Errorf("User-Agent %q", ua)
	}
	if got := roomURL("https://wasmdroid.dev", strings.Repeat("a", 32), ""); got != "wss://wasmdroid.dev/link/"+strings.Repeat("a", 32)+"?side=agent" {
		t.Errorf("url %s", got)
	}
	if got := roomURL("http://127.0.0.1:8505", "r", "tok"); got != "ws://127.0.0.1:8505/link/r?side=agent&back=1&token=tok" {
		t.Errorf("comeback url %s", got)
	}
}

// The room's messages are checked and rebuilt; anything else is not taken.
func TestRoomMessages(t *testing.T) {
	tok := strings.Repeat("A", 22)
	fp := strings.TrimSuffix(strings.Repeat("0A:", 32), ":")
	for _, c := range []struct {
		text string
		ok   bool
	}{
		{`{"t":"joined","ice":[{"urls":["stun:stun.cloudflare.com:3478"]}],"token":"` + tok + `"}`, true},
		{`{"t":"joined","ice":[],"token":"` + tok + `"}`, true},
		{`{"t":"joined","ice":[{"urls":"stun:x","username":"u","credential":"c"}],"token":"` + tok + `"}`, true},
		{`{"t":"joined","ice":[{"urls":[1]}],"token":"` + tok + `"}`, false},
		{`{"t":"joined","ice":{},"token":"` + tok + `"}`, false},
		{`{"t":"joined","ice":[],"token":"short"}`, false},
		{`{"t":"rejoined"}`, true},
		{`{"t":"rejoined","ice":[]}`, true},
		{`{"t":"hello","fp":"` + fp + `","mac":"m"}`, true},
		{`{"t":"hello","fp":"x","mac":"m"}`, false},
		{`{"t":"sdp","kind":"offer","sdp":"v=0","mac":"m"}`, true},
		{`{"t":"sdp","kind":"pranswer","sdp":"v=0","mac":"m"}`, false},
		{`{"t":"cand","c":{"candidate":"x"}}`, true},
		{`{"t":"cand"}`, false},
		{`{"t":"refuse","why":"no"}`, true},
		{`{"t":"cancel"}`, true},
		{`{"t":"cancel","why":"no-path"}`, true},
		{`{"t":"end","why":"freed"}`, true},
		{`{"t":"end","why":"later"}`, false},
		{`{"t":"bye","why":"off"}`, true},
		{`{"t":"approved"}`, true},
		{`{"t":"gone"}`, true},
		{`{"t":"back"}`, true},
		{`{"t":"pong"}`, true},
		{`{"t":"open","token":"` + tok + `"}`, false},
		{`{"t":"commit","c":"x"}`, false},
		{`[]`, false},
		{`{"t":"gone"`, false},
		{"{\"t\":\"gone\"}\xff", false},
	} {
		if _, ok := parseRoomMsg([]byte(c.text)); ok != c.ok {
			t.Errorf("%s: %v", c.text, ok)
		}
	}
	m, _ := parseRoomMsg([]byte(`{"t":"refuse","why":"a\u0000b` + strings.Repeat("c", 400) + `"}`))
	if strings.ContainsRune(m.Why, 0) || len([]rune(m.Why)) != 300 {
		t.Errorf("refuse why %q", m.Why)
	}
}
