// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

// The relay's part of an AI agent that opens phones of its own on this computer (the open check; the agent's calls,
// files and internet go over the link, not here). /agent/open takes the agent's program: it asks, the relay opens a
// tab in a browser, and /agent/ takes that tab's check-in, which vouches for the program's fingerprint. Messages are
// JSON texts with a type t (testdata/agent-open.json pins both sides).

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

const (
	openProtocol  = "wasmdroid-open.1"
	agentProtocol = "wasmdroid-agent.1"
	openV         = 1
)

// An open id lives two minutes; the program asks for at most four phones.
const openIDLife, openPhonesMax = 2 * time.Minute, 4

var roomHexRe = regexp.MustCompile(`^[0-9a-f]{32}$`)

var (
	openScreens   = []string{"1440", "1080", "720", "480"}
	openBusyWhys  = []string{"browser_full", "name_taken", "expired", "phone_busy", "bad_target"}
	openErrorWhys = []string{"not_allowed", "open_failed", "bad"}
)

// openReq is the program's `open`: the link it made for this phone (its secret and its certificate's fingerprint) and
// the phone's setup. Screen is the screen's short side: 1440, 1080, 720 or 480.
type openReq struct {
	V       int    `json:"v"`
	Secret  string `json:"secret"`
	Fp      string `json:"fp"`
	Name    string `json:"name,omitempty"`
	Android string `json:"android"`
	Lite    bool   `json:"lite"`
	Screen  string `json:"screen"`
	Fresh   bool   `json:"fresh"`
}

type (
	helloOut struct {
		T       string `json:"t"`
		V       int64  `json:"v"`
		Version string `json:"version"`
	}
	openIn struct {
		T string `json:"t"`
		openReq
	}
	welcomeMsg struct {
		T           string `json:"t"`
		Version     string `json:"version"`
		OpenAllowed bool   `json:"open_allowed"`
	}
	tabMsg struct {
		T         string `json:"t"`
		State     string `json:"state"`
		Name      string `json:"name,omitempty"`
		Continued *bool  `json:"continued,omitempty"`
		Why       string `json:"why,omitempty"`
	}
	errorMsg struct {
		T   string `json:"t"`
		Why string `json:"why"`
	}
	tabOpenMsg struct {
		T    string `json:"t"`
		V    int64  `json:"v"`
		ID   string `json:"id"`
		Room string `json:"room"`
	}
	claimedMsg struct {
		T         string `json:"t"`
		Name      string `json:"name"`
		Continued bool   `json:"continued"`
	}
	refusedMsg struct {
		T   string `json:"t"`
		Why string `json:"why"`
	}
	openedMsg struct {
		T       string `json:"t"`
		Name    string `json:"name"`
		Fresh   bool   `json:"fresh"`
		Android string `json:"android"`
		Lite    bool   `json:"lite"`
		Screen  string `json:"screen"`
		Fp      string `json:"fp"`
	}
	busyMsg struct {
		T   string `json:"t"`
		Why string `json:"why"`
	}
)

// cleanOpenName is a phone's name by v11's rule: trimmed, letters of any script, marks, digits, spaces, dashes and
// underscores, 1 to 40 characters.
func cleanOpenName(s string) (string, bool) {
	s = strings.TrimSpace(s)
	return s, phoneNameRe.MatchString(s)
}

func sameOpenName(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

func openText(m obj, k string, re func(string) bool) (string, error) {
	s, err := m.str(k)
	if err == nil && !re(s) {
		err = refuse("%s is not in its form", k)
	}
	return s, err
}

func openType(text []byte) (obj, string, error) {
	m, err := parseObj(text, ctlMax)
	if err != nil {
		return nil, "", err
	}
	t, err := m.str("t")
	return m, t, err
}

// decodeFromProgramOpen reads the program's hello and open.
func decodeFromProgramOpen(text []byte) (any, error) {
	m, t, err := openType(text)
	if err != nil {
		return nil, err
	}
	switch t {
	case "hello":
		v, e1 := m.num("v", 1, maxSafeInt)
		ver, e2 := m.str("version")
		if e2 == nil && (ver == "" || len(ver) > 40) {
			e2 = refuse("version is not a version")
		}
		if err := firstErr(e1, e2); err != nil {
			return nil, err
		}
		return helloOut{t, v, ver}, nil
	case "open":
		var r openReq
		var e [8]error
		v, e0 := m.num("v", openV, openV)
		r.V, e[0] = int(v), e0
		r.Secret, e[1] = openText(m, "secret", func(s string) bool { _, err := deriveKeys(s, linkNames); return err == nil })
		r.Fp, e[2] = openText(m, "fp", fpRe.MatchString)
		if m.has("name") {
			name, err := m.str("name")
			if err == nil {
				var ok bool
				if name, ok = cleanOpenName(name); !ok {
					err = refuse("name is not a phone's name")
				}
			}
			r.Name, e[3] = name, err
		}
		r.Android, e[4] = m.oneOf("android", androids)
		r.Lite, e[5] = m.boolean("lite")
		r.Screen, e[6] = m.oneOf("screen", openScreens)
		r.Fresh, e[7] = m.boolean("fresh")
		if err := firstErr(e[:]...); err != nil {
			return nil, err
		}
		if r.Lite && r.Android != "17" {
			return nil, refuse("lite is for Android 17")
		}
		if r.Lite && r.Screen != "480" {
			return nil, refuse("lite is for 480p")
		}
		return openIn{t, r}, nil
	}
	return nil, refuse("a message of an unknown type")
}

// decodeFromTab reads the tab's open, claimed and refused.
func decodeFromTab(text []byte) (any, error) {
	m, t, err := openType(text)
	if err != nil {
		return nil, err
	}
	switch t {
	case "open":
		v, e0 := m.num("v", openV, openV)
		id, e1 := openText(m, "id", secretRe.MatchString)
		room, e2 := openText(m, "room", roomHexRe.MatchString)
		if err := firstErr(e0, e1, e2); err != nil {
			return nil, err
		}
		return tabOpenMsg{t, v, id, room}, nil
	case "claimed":
		name, e1 := openText(m, "name", phoneNameRe.MatchString)
		cont, e2 := m.boolean("continued")
		if err := firstErr(e1, e2); err != nil {
			return nil, err
		}
		return claimedMsg{t, name, cont}, nil
	case "refused":
		why, err := m.oneOf("why", openBusyWhys)
		if err != nil {
			return nil, err
		}
		return refusedMsg{t, why}, nil
	}
	return nil, refuse("a message of an unknown type")
}

// decodeToProgramOpen reads what the relay tells the program: welcome, tab and error.
func decodeToProgramOpen(text []byte) (any, error) {
	m, t, err := openType(text)
	if err != nil {
		return nil, err
	}
	switch t {
	case "welcome":
		ver, e1 := m.str("version")
		ok, e2 := m.boolean("open_allowed")
		if err := firstErr(e1, e2); err != nil {
			return nil, err
		}
		return welcomeMsg{t, ver, ok}, nil
	case "tab":
		state, err := m.oneOf("state", []string{"claimed", "busy", "waiting"})
		if err != nil {
			return nil, err
		}
		switch state {
		case "claimed":
			name, e1 := openText(m, "name", phoneNameRe.MatchString)
			cont, e2 := m.boolean("continued")
			if err := firstErr(e1, e2); err != nil {
				return nil, err
			}
			return tabMsg{T: t, State: state, Name: name, Continued: &cont}, nil
		case "busy":
			why, err := m.oneOf("why", openBusyWhys)
			if err != nil {
				return nil, err
			}
			return tabMsg{T: t, State: state, Why: why}, nil
		}
		return tabMsg{T: t, State: state}, nil
	case "error":
		why, err := m.oneOf("why", openErrorWhys)
		if err != nil {
			return nil, err
		}
		return errorMsg{t, why}, nil
	}
	return nil, refuse("a message of an unknown type")
}

// agentURL is the URL of the agent's new tab: the page's facts, the relay's address, and in the fragment (which no
// server sees) the link's secret and the open id. No agent text goes into it: the name comes over /agent/.
func agentURL(origin string, port int, r openReq, id string) string {
	u := fmt.Sprintf("%s/?android=%s&new=1&agent=1&screen=%s", origin, r.Android, r.Screen)
	if r.Lite {
		u += "&lite=1"
	}
	return u + fmt.Sprintf("&wisp=ws://127.0.0.1:%d/#ai=%s&open=%s", port, r.Secret, id)
}

// AgentOpen serves /agent/open (the agent's program, Bearer Token, no Origin) and /agent/ (a tab the relay opened,
// the relay's Origin only).
type AgentOpen struct {
	Origin string
	Port   int
	Allow  bool // -agent-open
	Token  string
	Now    func() time.Time          // nil is time.Now
	Run    func(argv []string) error // nil is runOpen

	goos, browser string        // "" is runtime.GOOS and WASMDROID_BROWSER
	out           io.Writer     // the relay's terminal: where a URL that could not be opened goes
	tabWait       time.Duration // 0 is openIDLife (tests shorten it)
	version       string        // "" is relayVersion

	mu      sync.Mutex
	entries map[string]*openEntry // guarded by mu, by open id
}

// openEntry is one open the program asked for, until its answer went out.
type openEntry struct {
	id, room string
	req      openReq
	made     time.Time
	checked  bool // a tab used the id
	done     bool
	result   chan tabMsg
}

func newAgentOpen(origin string, port int, allow bool, token string, out io.Writer) *AgentOpen {
	return &AgentOpen{Origin: origin, Port: port, Allow: allow, Token: token, browser: os.Getenv("WASMDROID_BROWSER"), out: out}
}

func (a *AgentOpen) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

func (a *AgentOpen) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	switch req.URL.Path {
	case "/agent/open":
		a.serveProgram(w, req)
	case "/agent/":
		a.serveTab(w, req)
	default:
		http.NotFound(w, req)
	}
}

func (a *AgentOpen) allowed() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.Allow
}

// serveProgram: no Origin header (no web page), Host 127.0.0.1:<port>, the token; refusals are 401, which an old
// relay's 403 tells apart.
func (a *AgentOpen) serveProgram(w http.ResponseWriter, req *http.Request) {
	bearer, ok := strings.CutPrefix(req.Header.Get("Authorization"), "Bearer ")
	if len(req.Header.Values("Origin")) != 0 || req.Host != net.JoinHostPort("127.0.0.1", strconv.Itoa(a.Port)) ||
		!ok || a.Token == "" || subtle.ConstantTimeCompare([]byte(bearer), []byte(a.Token)) != 1 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	if req.Header.Get("Upgrade") == "" {
		w.WriteHeader(http.StatusUpgradeRequired)
		return
	}
	if !offersProtocol(req.Header, openProtocol) {
		http.Error(w, "this needs the WebSocket protocol "+openProtocol, http.StatusBadRequest)
		return
	}
	c, err := websocket.Accept(w, req, &websocket.AcceptOptions{Subprotocols: []string{openProtocol}, InsecureSkipVerify: true, CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return
	}
	c.SetReadLimit(ctlMax)
	defer c.CloseNow()
	a.program(c, req.Context())
}

func (a *AgentOpen) send(c *websocket.Conn, m any) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return c.Write(ctx, websocket.MessageText, encodeWire(m))
}

func (a *AgentOpen) program(c *websocket.Conn, ctx context.Context) {
	for {
		_, b, err := c.Read(ctx)
		if err != nil {
			return
		}
		msg, err := decodeFromProgramOpen(b)
		if err != nil {
			a.send(c, errorMsg{"error", "bad"})
			c.Close(websocket.StatusPolicyViolation, "")
			return
		}
		switch m := msg.(type) {
		case helloOut:
			ver := a.version
			if ver == "" {
				ver = relayVersion
			}
			if a.send(c, welcomeMsg{"welcome", ver, a.allowed()}) != nil {
				return
			}
		case openIn:
			// Nothing more is read; a socket that closes ends the wait.
			a.open(c, c.CloseRead(ctx), m.openReq)
			c.Close(websocket.StatusNormalClosure, "")
			return
		}
	}
}

// open opens the tab for r and passes the tab's answer on.
func (a *AgentOpen) open(c *websocket.Conn, ctx context.Context, r openReq) {
	if !a.allowed() {
		a.send(c, errorMsg{"error", "not_allowed"})
		return
	}
	idb := make([]byte, 16)
	rand.Read(idb)
	id := b64u.EncodeToString(idb)
	k, _ := deriveKeys(r.Secret, linkNames)
	e := &openEntry{id: id, room: k.room, req: r, made: a.now(), result: make(chan tabMsg, 1)}
	if !a.add(e) {
		a.send(c, tabMsg{T: "tab", State: "busy", Why: "phone_busy"})
		return
	}
	// The name is free again before the program hears the answer.
	reply := func(m any) {
		a.drop(e)
		a.send(c, m)
	}
	defer a.drop(e)
	url := agentURL(a.Origin, a.Port, r, id)
	goos, browser := a.goos, a.browser
	if goos == "" {
		goos = runtime.GOOS
	}
	argv, err := openArgv(goos, browser, url)
	if err == nil {
		run := a.Run
		if run == nil {
			run = runOpen
		}
		err = run(argv)
	}
	if err != nil {
		if a.out != nil {
			fmt.Fprintf(a.out, "The relay could not open a browser for your AI agent. Open this address yourself: %s\n", url)
		}
		reply(errorMsg{"error", "open_failed"})
		return
	}
	wait := a.tabWait
	if wait == 0 {
		wait = openIDLife
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case m := <-e.result:
		reply(m)
	case <-t.C:
		a.mu.Lock()
		checked := e.checked
		a.mu.Unlock()
		if checked {
			reply(tabMsg{T: "tab", State: "busy", Why: "expired"})
		} else {
			reply(tabMsg{T: "tab", State: "waiting"})
		}
	case <-ctx.Done():
	}
}

// add registers e unless another open holds its name.
func (a *AgentOpen) add(e *openEntry) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.entries == nil {
		a.entries = map[string]*openEntry{}
	}
	for id, o := range a.entries {
		if o.done {
			delete(a.entries, id)
		} else if e.req.Name != "" && sameOpenName(o.req.Name, e.req.Name) {
			return false
		}
	}
	a.entries[e.id] = e
	return true
}

func (a *AgentOpen) drop(e *openEntry) {
	a.mu.Lock()
	e.done = true
	delete(a.entries, e.id)
	a.mu.Unlock()
}

// serveTab: exactly the relay's Origin and the subprotocol, as /adb/.
func (a *AgentOpen) serveTab(w http.ResponseWriter, req *http.Request) {
	if req.Header.Get("Upgrade") == "" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusUpgradeRequired)
		io.WriteString(w, "wasmdroid's relay: the tabs that your AI agent opens check in here.\n")
		return
	}
	if o := req.Header.Values("Origin"); len(o) != 1 || o[0] != a.Origin {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	if !offersProtocol(req.Header, agentProtocol) {
		http.Error(w, "this needs the WebSocket protocol "+agentProtocol, http.StatusBadRequest)
		return
	}
	c, err := websocket.Accept(w, req, &websocket.AcceptOptions{Subprotocols: []string{agentProtocol}, InsecureSkipVerify: true, CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return
	}
	c.SetReadLimit(ctlMax)
	defer c.CloseNow()
	a.tab(c, req.Context())
}

func (a *AgentOpen) tab(c *websocket.Conn, ctx context.Context) {
	wait := a.tabWait
	if wait == 0 {
		wait = openIDLife
	}
	ctx, cancel := context.WithTimeout(ctx, wait+time.Minute)
	defer cancel()
	_, b, err := c.Read(ctx)
	if err != nil {
		return
	}
	msg, err := decodeFromTab(b)
	open, ok := msg.(tabOpenMsg)
	if err != nil || !ok {
		c.Close(websocket.StatusPolicyViolation, "")
		return
	}
	a.mu.Lock()
	e := a.entries[open.ID]
	good := e != nil && !e.checked && !e.done && a.now().Sub(e.made) <= openIDLife && e.room == open.Room
	if good {
		e.checked = true
	}
	a.mu.Unlock()
	if !good {
		a.send(c, busyMsg{"busy", "expired"})
		c.Close(websocket.StatusNormalClosure, "")
		return
	}
	r := e.req
	if a.send(c, openedMsg{"opened", r.Name, r.Fresh, r.Android, r.Lite, r.Screen, r.Fp}) != nil {
		return
	}
	_, b, err = c.Read(ctx)
	if err != nil {
		return
	}
	var out tabMsg
	switch m := mustDecodeTab(b).(type) {
	case claimedMsg:
		out = tabMsg{T: "tab", State: "claimed", Name: m.Name, Continued: &m.Continued}
	case refusedMsg:
		out = tabMsg{T: "tab", State: "busy", Why: m.Why}
	default:
		c.Close(websocket.StatusPolicyViolation, "")
		return
	}
	select {
	case e.result <- out:
	default:
	}
	c.Close(websocket.StatusNormalClosure, "")
}

func mustDecodeTab(b []byte) any {
	m, err := decodeFromTab(b)
	if err != nil {
		return nil
	}
	return m
}
