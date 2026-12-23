// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

// The room's agent side: one link's room on the site (the Worker's LinkRoom, or serve-local's), a socket at a time,
// pinged every roomPing, back with back=1 and the seat's token after a drop (the page's roomLink rules). While this
// program holds the phone the room is dialled again without end: a running data channel does not need the room.
// Frames come as text (the Worker) or binary (serve-local); each is one JSON message, checked and rebuilt.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/coder/websocket"
)

// The room's closes of a refused connect.
const (
	roomNoRoom   = 4404
	roomTaken    = 4409
	roomTooMany  = 4429
	roomNoAnswer = 4001 // this side's own: no pong, or no first message
)

// roomMsg is one room message to the agent, rebuilt from its own fields.
type roomMsg struct {
	T     string
	ICE   []iceServer // joined, rejoined
	Token string      // joined
	FP    string      // hello
	Mac   string      // hello, sdp
	Kind  string      // sdp
	SDP   string      // sdp
	C     json.RawMessage
	Why   string // refuse, cancel, end, bye
}

type iceServer struct {
	URLs                 []string
	Username, Credential string
}

// The ends a room gives the agent.
var roomEnds = []string{"refused", "expired", "cancelled", "freed", "bye", "broken", "gone"}

// parseRoomMsg is the room's message, or ok false for anything else (the link treats it as broken).
func parseRoomMsg(text []byte) (roomMsg, bool) {
	if !utf8.Valid(text) || !json.Valid(text) {
		return roomMsg{}, false
	}
	m, err := objOf(text)
	if err != nil {
		return roomMsg{}, false
	}
	t, _ := m.str("t")
	r := roomMsg{T: t}
	text_ := func(k string) (string, bool) { s, err := m.str(k); return s, err == nil }
	switch t {
	case "joined", "rejoined":
		if t == "joined" || m.has("ice") {
			ice, ok := iceOf(m["ice"])
			if !ok {
				return roomMsg{}, false
			}
			r.ICE = ice
		}
		if t == "joined" {
			tok, ok := text_("token")
			if !ok || !tokenOK(tok) {
				return roomMsg{}, false
			}
			r.Token = tok
		}
	case "hello":
		fp, ok1 := text_("fp")
		mac, ok2 := text_("mac")
		if !ok1 || !ok2 || !fpRe.MatchString(fp) {
			return roomMsg{}, false
		}
		r.FP, r.Mac = fp, mac
	case "sdp":
		kind, ok1 := text_("kind")
		sdp, ok2 := text_("sdp")
		mac, ok3 := text_("mac")
		if !ok1 || !ok2 || !ok3 || (kind != "offer" && kind != "answer") {
			return roomMsg{}, false
		}
		r.Kind, r.SDP, r.Mac = kind, sdp, mac
	case "cand":
		if !m.has("c") {
			return roomMsg{}, false
		}
		r.C = m["c"]
	case "refuse", "bye":
		why, ok := text_("why")
		if !ok {
			return roomMsg{}, false
		}
		r.Why = cleanWhy(why)
	case "cancel":
		if m.has("why") {
			why, ok := text_("why")
			if !ok {
				return roomMsg{}, false
			}
			r.Why = why
		}
	case "end":
		why, ok := text_("why")
		if !ok || !oneOf(why, roomEnds) {
			return roomMsg{}, false
		}
		r.Why = why
	case "approved", "gone", "back", "pong":
	default:
		return roomMsg{}, false
	}
	return r, true
}

// cleanWhy: the page's words without control characters, at most 300 characters.
func cleanWhy(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	if r := []rune(s); len(r) > 300 {
		s = string(r[:300])
	}
	return s
}

// tokenOK: a seat's token, 22 base64url characters.
func tokenOK(s string) bool { return secretRe.MatchString(s) }

// iceOf is the room's ICE servers, each rebuilt from urls (one or a list) and text username and credential.
func iceOf(raw json.RawMessage) ([]iceServer, bool) {
	var list []json.RawMessage
	if b := bytes.TrimSpace(raw); len(b) == 0 || b[0] != '[' || json.Unmarshal(b, &list) != nil {
		return nil, false
	}
	out := []iceServer{}
	for _, item := range list {
		s, err := objOf(item)
		if err != nil {
			return nil, false
		}
		var srv iceServer
		if one, err := s.str("urls"); err == nil {
			srv.URLs = []string{one}
		} else {
			var urls []json.RawMessage
			if b := bytes.TrimSpace(s["urls"]); len(b) == 0 || b[0] != '[' || json.Unmarshal(b, &urls) != nil {
				return nil, false
			}
			for _, u := range urls {
				var v string
				if !isString(u) || json.Unmarshal(u, &v) != nil {
					return nil, false
				}
				srv.URLs = append(srv.URLs, v)
			}
		}
		for k, to := range map[string]*string{"username": &srv.Username, "credential": &srv.Credential} {
			if s.has(k) {
				v, err := s.str(k)
				if err != nil {
					return nil, false
				}
				*to = v
			}
		}
		out = append(out, srv)
	}
	return out, true
}

// roomURL is the room's socket: ws or wss as the site, /link/<room>?side=agent, with a token &back=1&token=<token>.
func roomURL(origin, room, token string) string {
	u := origin
	switch {
	case strings.HasPrefix(u, "https://"):
		u = "wss://" + strings.TrimPrefix(u, "https://")
	case strings.HasPrefix(u, "http://"):
		u = "ws://" + strings.TrimPrefix(u, "http://")
	}
	u += "/link/" + room + "?side=agent"
	if token != "" {
		u += "&back=1&token=" + token
	}
	return u
}

// errHTTP is a dial the site answered without a WebSocket.
type errHTTP struct{ status int }

func (e errHTTP) Error() string { return http.StatusText(e.status) }

// dialRoom is the program's dial: no Origin header (no web page can be the agent) and its own User-Agent.
func dialRoom(ctx context.Context, url string) (*websocket.Conn, error) {
	c, res, err := websocket.Dial(ctx, url, &websocket.DialOptions{
		HTTPHeader:      http.Header{"User-Agent": {"wasmdroid-mcp/" + relayVersion}},
		CompressionMode: websocket.CompressionDisabled,
	})
	if err != nil {
		if res != nil && res.StatusCode != http.StatusSwitchingProtocols {
			return nil, errHTTP{res.StatusCode}
		}
		return nil, err
	}
	c.SetReadLimit(roomReadMax)
	return c, nil
}

// roomReadMax: the room's messages are at most 64 KiB of text, so 256 KiB of UTF-8.
const roomReadMax = 256 << 10

// roomSock is one socket to the room: its reader posts each frame to the link's loop, its writer sends in order.
type roomSock struct {
	c    *websocket.Conn
	out  chan []byte // nil: close normally after what is before it
	done chan struct{}
}

// roomSide is the link's room state; only the link's loop touches it.
type roomSide struct {
	sock     *roomSock // the socket being tried, or the one the link is up on
	up       bool      // the socket had its first message
	token    string
	tries    int  // failed tries since the last drop
	tabTries int  // an opened phone's joins before its tab opened the room
	answered bool // the last ping had its pong
	ended    bool // the room said `end`: its close is expected
	timer    *time.Timer
	queue    [][]byte // control messages while the socket is down
	fresh    bool     // the next dial is a join, not a comeback
}

// roomDial tries the room: a join, or a comeback with the seat's token.
func (r *linkReq) roomDial() {
	rs := &r.room
	token := rs.token
	if rs.fresh {
		token = ""
	}
	s := &roomSock{out: make(chan []byte, 64), done: make(chan struct{})}
	rs.sock, rs.up, rs.ended = s, false, false
	r.roomArm(2*r.l.times.roomPing, func() { r.roomDrop(s) })
	url := roomURL(r.l.Origin, r.k.room, token)
	dial := r.l.Dial
	if dial == nil {
		dial = dialRoom
	}
	go func() {
		ctx, cancel := context.WithTimeout(r.ctx, 2*r.l.times.roomPing)
		c, err := dial(ctx, url)
		cancel()
		r.do(func() { r.roomDialed(s, c, err) })
	}()
}

func (r *linkReq) roomDialed(s *roomSock, c *websocket.Conn, err error) {
	if s != r.room.sock || r.over() {
		if c != nil {
			c.CloseNow()
		}
		return
	}
	if err != nil {
		code := 1006
		var h errHTTP
		if errors.As(err, &h) && h.status == http.StatusTooManyRequests {
			code = roomTooMany
		}
		r.roomLost(s, code)
		return
	}
	s.c = c
	// Not the request's context: its end must not cut the last bye; the writer's close ends the reader.
	go s.write()
	go func() {
		for {
			_, b, err := c.Read(context.Background())
			if err != nil {
				code := int(websocket.CloseStatus(err))
				r.do(func() { r.roomLost(s, code) })
				return
			}
			r.do(func() { r.roomFrame(s, b) })
		}
	}()
}

func (s *roomSock) write() {
	defer close(s.done)
	for b := range s.out {
		if b == nil {
			s.c.Close(websocket.StatusNormalClosure, "")
			return
		}
		wctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := s.c.Write(wctx, websocket.MessageText, b)
		cancel()
		if err != nil {
			s.c.CloseNow()
			return
		}
	}
}

// put hands a frame to the socket's writer; a writer that cannot keep up loses its socket.
func (s *roomSock) put(b []byte) bool {
	select {
	case s.out <- b:
		return true
	default:
		return false
	}
}

func (r *linkReq) roomFrame(s *roomSock, b []byte) {
	rs := &r.room
	if s != rs.sock || r.over() {
		return
	}
	m, ok := parseRoomMsg(b)
	if !ok {
		m = roomMsg{T: "end", Why: "broken"}
	}
	if !rs.up {
		rs.up, rs.tries, rs.answered = true, 0, true
		r.roomArm(r.l.times.roomPing, r.roomPing)
		queued := rs.queue
		rs.queue = nil
		// A comeback's seat gets what waited; a new seat starts its own order.
		if m.T == "rejoined" {
			for _, q := range queued {
				s.put(q)
			}
		}
	}
	if m.T == "pong" {
		rs.answered = true
		return
	}
	if m.T == "end" {
		rs.ended = true
	}
	r.fromRoom(m)
}

// roomPing pings the room; a ping still without its pong at the next one drops the socket.
func (r *linkReq) roomPing() {
	rs := &r.room
	if !rs.answered {
		r.roomDrop(rs.sock)
		return
	}
	rs.answered = false
	r.roomSay(map[string]string{"t": "ping"})
	r.roomArm(r.l.times.roomPing, r.roomPing)
}

// roomDrop closes a socket that does not answer and treats it as lost.
func (r *linkReq) roomDrop(s *roomSock) {
	if s == nil || s != r.room.sock {
		return
	}
	if s.c != nil {
		go s.c.Close(roomNoAnswer, "")
	}
	r.roomLost(s, roomNoAnswer)
}

// roomLost: the current socket closed or could not be made.
func (r *linkReq) roomLost(s *roomSock, code int) {
	rs := &r.room
	if s != rs.sock || r.over() {
		return
	}
	wasUp, ended := rs.up, rs.ended
	rs.sock, rs.up = nil, false
	r.roomDisarm()
	if s.c != nil {
		close(s.out)
	}
	switch {
	case r.held():
		// While the phone is held, a room that goes away ends nothing: back to the seat, then new joins, without end.
		if ended || rs.token == "" || (!wasUp && (code == roomNoRoom || code == roomTaken)) {
			rs.fresh = true
		}
		if !wasUp {
			rs.tries++
		}
		r.roomArm(r.l.times.back[min(rs.tries, len(r.l.times.back)-1)], r.roomDial)
	case ended:
		// The room let this side go and fromRoom said why; a close without that reason is a broken room.
		r.finish(agentErr("link_ended", "the phone's room ended the request: call connect_phone again with the link"))
	case !wasUp && rs.token == "" && code == roomNoRoom && r.closeOK != nil:
		// An opened phone's tab has not opened the room yet: tried again, for at most tabRoom.
		if rs.tabTries++; rs.tabTries >= max(1, int(r.l.times.tabRoom/r.l.times.retry)) {
			r.finish(agentErr("tab_waiting", "the new tab did not open its link within 2 minutes: ask your user to look at the tab, then call open_phone again"))
			return
		}
		r.roomArm(r.l.times.retry, r.roomDial)
	case !wasUp && rs.token == "":
		r.finish(firstRefusal(code))
	default:
		if !wasUp {
			if code == roomNoRoom || code == roomTaken {
				r.finish(linkEnded())
				return
			}
			if rs.tries++; rs.tries >= len(r.l.times.back) {
				r.finish(unreachable())
				return
			}
		}
		r.roomArm(r.l.times.back[rs.tries], r.roomDial)
	}
}

// firstRefusal is the answer to a first join the room refused.
func firstRefusal(code int) *AgentErr {
	switch code {
	case roomNoRoom:
		return linkEnded()
	case roomTaken, roomTooMany:
		return agentErr("phone_busy", "another AI holds this phone's link or is asking for it: wait, or ask your user for another phone")
	}
	return unreachable()
}

func linkEnded() *AgentErr {
	return agentErr("link_ended", "the phone's link is not on: ask your user to turn the link on again and send the new link")
}

func unreachable() *AgentErr {
	return agentErr("site_unreachable", "this program cannot reach the phone's site: check this computer's internet")
}

// roomSay sends one message: at once while the socket is up; while it is down, control messages wait and the rest
// (sdp, cand, ping) are dropped.
func (r *linkReq) roomSay(m any) {
	b := encodeWire(m)
	rs := &r.room
	if rs.up && rs.sock != nil {
		if !rs.sock.put(b) {
			r.roomDrop(rs.sock)
		}
		return
	}
	var t struct{ T string }
	json.Unmarshal(b, &t)
	if t.T != "sdp" && t.T != "cand" && t.T != "ping" && len(rs.queue) < 64 {
		rs.queue = append(rs.queue, b)
	}
}

func (r *linkReq) roomArm(d time.Duration, f func()) {
	r.roomDisarm()
	var t *time.Timer
	t = time.AfterFunc(d, func() {
		r.do(func() {
			if r.room.timer == t {
				r.room.timer = nil
				f()
			}
		})
	})
	r.room.timer = t
}

func (r *linkReq) roomDisarm() {
	if r.room.timer != nil {
		r.room.timer.Stop()
		r.room.timer = nil
	}
}

// roomClose ends the room socket: after what it holds, a normal close.
func (r *linkReq) roomClose() {
	rs := &r.room
	r.roomDisarm()
	if s := rs.sock; s != nil {
		rs.sock = nil
		if s.c != nil && !s.put(nil) {
			go s.c.CloseNow()
		}
	}
}
