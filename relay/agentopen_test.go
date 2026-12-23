// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

const testSite = "https://wasmdroid.test"

func freeTCPPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

// startRelayProgram runs this test binary as the relay program with args (TestMain's WASMDROID_RELAY_ARGS).
func startRelayProgram(t *testing.T, args string, env ...string) (*exec.Cmd, *syncBuffer) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe)
	cmd.Env = append(append(os.Environ(), "WASMDROID_RELAY_ARGS="+args), env...)
	out := &syncBuffer{}
	cmd.Stdout = out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill() })
	return cmd, out
}

// openRig is the relay's /agent/open and /agent/ on a test server, with a clock and a program that records itself.
type openRig struct {
	t     *testing.T
	ao    *AgentOpen
	srv   *httptest.Server
	port  int
	token string
	out   *syncBuffer

	mu      sync.Mutex
	now     time.Time
	ran     [][]string
	runWith func(argv []string) error
}

func newOpenRig(t *testing.T, allow bool) *openRig {
	t.Helper()
	r := &openRig{t: t, token: strings.Repeat("ab", 32), now: time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC), out: &syncBuffer{}}
	r.ao = &AgentOpen{Origin: testSite, Allow: allow, Token: r.token, Now: r.clock, Run: r.run}
	r.ao.out = r.out
	r.ao.tabWait = time.Second
	r.srv = httptest.NewServer(r.ao)
	t.Cleanup(r.srv.Close)
	r.port = r.srv.Listener.Addr().(*net.TCPAddr).Port
	r.ao.Port = r.port
	return r
}

func (r *openRig) clock() time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.now
}

func (r *openRig) advance(d time.Duration) {
	r.mu.Lock()
	r.now = r.now.Add(d)
	r.mu.Unlock()
}

func (r *openRig) run(argv []string) error {
	r.mu.Lock()
	r.ran = append(r.ran, argv)
	f := r.runWith
	r.mu.Unlock()
	if f != nil {
		return f(argv)
	}
	return nil
}

func (r *openRig) runs() [][]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([][]string(nil), r.ran...)
}

// waitRun waits for the n-th program run and gives its URL (the last argument).
func (r *openRig) waitRun(n int) string {
	r.t.Helper()
	within(r.t, 5*time.Second, "the program ran", func() bool { return len(r.runs()) >= n })
	argv := r.runs()[n-1]
	return argv[len(argv)-1]
}

func (r *openRig) wsURL(path string) string { return fmt.Sprintf("ws://127.0.0.1:%d%s", r.port, path) }

func (r *openRig) program() *websocket.Conn {
	r.t.Helper()
	c, _, err := websocket.Dial(context.Background(), r.wsURL("/agent/open"), &websocket.DialOptions{
		Subprotocols: []string{openProtocol}, HTTPHeader: http.Header{"Authorization": {"Bearer " + r.token}}})
	if err != nil {
		r.t.Fatalf("the program's dial: %v", err)
	}
	r.t.Cleanup(func() { c.CloseNow() })
	return c
}

func (r *openRig) tab() *websocket.Conn {
	r.t.Helper()
	c, _, err := websocket.Dial(context.Background(), r.wsURL("/agent/"), &websocket.DialOptions{
		Subprotocols: []string{agentProtocol}, HTTPHeader: http.Header{"Origin": {testSite}}})
	if err != nil {
		r.t.Fatalf("the tab's dial: %v", err)
	}
	r.t.Cleanup(func() { c.CloseNow() })
	return c
}

func say(t *testing.T, c *websocket.Conn, m any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := c.Write(ctx, websocket.MessageText, encodeWire(m)); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func hear(t *testing.T, c *websocket.Conn) map[string]any {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, b, err := c.Read(ctx)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("%q: %v", b, err)
	}
	return m
}

const testFp = "00:01:02:03:04:05:06:07:08:09:0A:0B:0C:0D:0E:0F:10:11:12:13:14:15:16:17:18:19:1A:1B:1C:1D:1E:1F"

func testOpenReq() openReq {
	return openReq{V: 1, Secret: testSecret, Fp: testFp, Android: "17", Screen: "1080"}
}

type openMsgOut struct {
	T string `json:"t"`
	openReq
}

// fragment is the URL's #ai=<secret>&open=<id>.
func fragment(t *testing.T, raw string) (secret, id string) {
	t.Helper()
	_, frag, ok := strings.Cut(raw, "#")
	if !ok {
		t.Fatalf("no fragment in the URL")
	}
	q, err := url.ParseQuery(frag)
	if err != nil {
		t.Fatal(err)
	}
	return q.Get("ai"), q.Get("open")
}

func roomOf(t *testing.T, secret string) string {
	t.Helper()
	k, err := deriveKeys(secret, linkNames)
	if err != nil {
		t.Fatal(err)
	}
	return k.room
}

// ---- the fixture ----

type openFixture struct {
	Limits map[string]int64
	Rules  map[string]string
	Enums  map[string][]string
	Rows   map[string][]wireRow
	Names  []struct {
		Name string
		OK   bool
	}
}

func readOpenFixture(t *testing.T) openFixture {
	t.Helper()
	b, err := os.ReadFile("testdata/agent-open.json")
	if err != nil {
		t.Fatal(err)
	}
	var f openFixture
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	f.Rows = map[string][]wireRow{}
	var raw map[string]json.RawMessage
	json.Unmarshal(b, &raw)
	for _, k := range []string{"fromProgram", "fromTab", "toProgram", "toTab"} {
		var rows []wireRow
		if err := json.Unmarshal(raw[k], &rows); err != nil {
			t.Fatal(k, err)
		}
		f.Rows[k] = rows
	}
	return f
}

// Every message of the open check decodes to its rebuilt form or is refused, as the page says; the limits, the
// lists and the name rule are the page's.
func TestAgentOpenMessagesAsTheFixture(t *testing.T) {
	f := readOpenFixture(t)
	if f.Limits["OPEN_V"] != openV || f.Limits["OPEN_ID_LIFE_MS"] != openIDLife.Milliseconds() || f.Limits["OPEN_PHONES_MAX"] != openPhonesMax {
		t.Errorf("limits %v", f.Limits)
	}
	if f.Rules["phoneName"] != phoneNameRe.String() || f.Rules["secret"] != secretRe.String() || f.Rules["fp"] != fpRe.String() ||
		f.Rules["openId"] != secretRe.String() || f.Rules["room"] != roomHexRe.String() {
		t.Errorf("rules %v", f.Rules)
	}
	for name, mine := range map[string][]string{"android": androids, "screen": openScreens, "busyWhy": openBusyWhys, "errorWhy": openErrorWhys} {
		if fmt.Sprint(f.Enums[name]) != fmt.Sprint(mine) {
			t.Errorf("%s %q, the page's %q", name, mine, f.Enums[name])
		}
	}
	decoders := map[string]func([]byte) (any, error){
		"fromProgram": decodeFromProgramOpen, "fromTab": decodeFromTab, "toProgram": decodeToProgramOpen, "toTab": decodeToTab,
	}
	n := 0
	for dir, rows := range f.Rows {
		for _, r := range rows {
			n++
			got, err := decoders[dir]([]byte(r.Text))
			switch {
			case r.Refused && err == nil:
				t.Errorf("%s %q: taken as %+v", dir, r.Note, got)
			case r.Refused:
				if _, ok := err.(errWire); !ok {
					t.Errorf("%s %q: %T", dir, r.Note, err)
				}
			case err != nil:
				t.Errorf("%s %q: %v", dir, r.Note, err)
			case !sameJSON(t, encodeWire(got), r.OK):
				t.Errorf("%s %q: %s, the page's %s", dir, r.Note, encodeWire(got), r.OK)
			}
		}
	}
	if n < 80 {
		t.Errorf("only %d rows", n)
	}
	for _, c := range f.Names {
		if _, ok := cleanOpenName(c.Name); ok != c.OK {
			t.Errorf("name %q: %v, the page's %v", c.Name, ok, c.OK)
		}
	}
}

// ---- the URL ----

func TestAgentURL(t *testing.T) {
	const id = "b3BlbiBpZCBvZiAxNiBieQ"
	r := testOpenReq()
	r.Lite, r.Screen, r.Name = true, "480", `my "shop" & co`
	want := "https://wasmdroid.dev/?android=17&new=1&agent=1&screen=480&lite=1&wisp=ws://127.0.0.1:6001/#ai=" + testSecret + "&open=" + id
	if got := agentURL("https://wasmdroid.dev", 6001, r, id); got != want {
		t.Errorf("17 lite at 480:\n%s\nwant\n%s", got, want)
	}
	r = testOpenReq()
	r.Android, r.Screen, r.Name, r.Fresh = "16", "720", "shop ping", true
	want = "http://127.0.0.1:8505/?android=16&new=1&agent=1&screen=720&wisp=ws://127.0.0.1:6002/#ai=" + testSecret + "&open=" + id
	got := agentURL("http://127.0.0.1:8505", 6002, r, id)
	if got != want {
		t.Errorf("16 at 720:\n%s\nwant\n%s", got, want)
	}
	for _, bad := range []string{"shop", "ping", "%20", "name"} {
		if strings.Contains(got, bad) {
			t.Errorf("the URL has %q", bad)
		}
	}
}

// ---- /agent/open ----

// rawUpgrade makes a WebSocket upgrade request with the headers it is given; it gives the status.
func rawUpgrade(t *testing.T, r *openRig, path, host string, header map[string]string) int {
	t.Helper()
	req, _ := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d%s", r.port, path), nil)
	req.Host = host
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Sec-WebSocket-Version", "13")
	req.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	for k, v := range header {
		req.Header.Set(k, v)
	}
	res, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	return res.StatusCode
}

// No page and no other program on this computer gets in: an Origin header, a Host that is not 127.0.0.1:<port>, no
// token or another one are 401 (an old relay's 403 tells apart); the right ones open.
func TestAgentOpenRefusals(t *testing.T) {
	r := newOpenRig(t, true)
	host := fmt.Sprintf("127.0.0.1:%d", r.port)
	good := map[string]string{"Authorization": "Bearer " + r.token, "Sec-WebSocket-Protocol": openProtocol}
	with := func(k, v string) map[string]string {
		m := map[string]string{}
		for a, b := range good {
			m[a] = b
		}
		if v == "" {
			delete(m, k)
		} else {
			m[k] = v
		}
		return m
	}
	for _, c := range []struct {
		name, host string
		h          map[string]string
		want       int
	}{
		{"an Origin header", host, with("Origin", testSite), 401},
		{"an Origin header of the relay's page", host, with("Origin", "http://127.0.0.1"), 401},
		{"a Host of a name", fmt.Sprintf("evil.test:%d", r.port), good, 401},
		{"a Host without the port", "127.0.0.1", good, 401},
		{"a Host of localhost", fmt.Sprintf("localhost:%d", r.port), good, 401},
		{"no token", host, with("Authorization", ""), 401},
		{"another token", host, with("Authorization", "Bearer "+strings.Repeat("cd", 32)), 401},
		{"a token without Bearer", host, with("Authorization", r.token), 401},
		{"a token of another length", host, with("Authorization", "Bearer "+r.token[:10]), 401},
		{"no subprotocol", host, with("Sec-WebSocket-Protocol", ""), 400},
		{"the right ones", host, good, 101},
	} {
		if got := rawUpgrade(t, r, "/agent/open", c.host, c.h); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
	// A plain request without a token is refused too, and says nothing of what is behind it.
	res, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/agent/open", r.port))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 401 {
		t.Errorf("a plain GET: %d", res.StatusCode)
	}
	if len(r.runs()) != 0 {
		t.Errorf("a program ran")
	}
}

// hello and welcome: the relay's version and its allowance.
func TestAgentOpenHello(t *testing.T) {
	for _, allow := range []bool{true, false} {
		r := newOpenRig(t, allow)
		c := r.program()
		say(t, c, map[string]any{"t": "hello", "v": 1, "version": "9.9.9"})
		m := hear(t, c)
		if m["t"] != "welcome" || m["version"] != relayVersion || m["open_allowed"] != allow {
			t.Errorf("allow %v: welcome %v", allow, m)
		}
	}
}

// Without -agent-open nothing runs: not_allowed, whatever the program sends.
func TestAgentOpenNeedsTheAllowance(t *testing.T) {
	r := newOpenRig(t, false)
	c := r.program()
	say(t, c, openMsgOut{"open", testOpenReq()})
	if m := hear(t, c); m["t"] != "error" || m["why"] != "not_allowed" {
		t.Errorf("answer %v", m)
	}
	time.Sleep(100 * time.Millisecond)
	if len(r.runs()) != 0 {
		t.Errorf("a program ran: %q", r.runs())
	}
}

// A message the relay does not take ends the socket with an error, and no program runs.
func TestAgentOpenBadMessage(t *testing.T) {
	r := newOpenRig(t, true)
	c := r.program()
	req := testOpenReq()
	req.Android, req.Lite = "16", true
	say(t, c, openMsgOut{"open", req})
	if m := hear(t, c); m["t"] != "error" || m["why"] != "bad" {
		t.Errorf("answer %v", m)
	}
	if len(r.runs()) != 0 {
		t.Errorf("a program ran")
	}
}

// open starts the program with the URL (through openArgv's table) and waits for the tab: claimed passes through.
func TestAgentOpenRunsTheProgramAndPassesTheClaim(t *testing.T) {
	r := newOpenRig(t, true)
	r.ao.goos, r.ao.browser = "linux", ""
	c := r.program()
	req := testOpenReq()
	req.Name = "shopping"
	say(t, c, openMsgOut{"open", req})
	raw := r.waitRun(1)
	argv := r.runs()[0]
	if len(argv) != 2 || argv[0] != "xdg-open" {
		t.Errorf("argv %q", argv)
	}
	secret, id := fragment(t, raw)
	if secret != testSecret || !secretRe.MatchString(id) || !strings.HasPrefix(raw, testSite+"/?android=17&new=1&agent=1&screen=1080&wisp=ws://127.0.0.1:"+strconv.Itoa(r.port)+"/#ai=") || strings.Contains(raw, "shopping") {
		t.Errorf("url %s", raw)
	}
	tab := r.tab()
	say(t, tab, map[string]any{"t": "open", "v": 1, "id": id, "room": roomOf(t, secret)})
	m := hear(t, tab)
	if m["t"] != "opened" || m["name"] != "shopping" || m["fp"] != testFp || m["android"] != "17" || m["lite"] != false || m["screen"] != "1080" || m["fresh"] != false {
		t.Errorf("opened %v", m)
	}
	say(t, tab, map[string]any{"t": "claimed", "name": "shopping", "continued": true})
	if m := hear(t, c); m["t"] != "tab" || m["state"] != "claimed" || m["name"] != "shopping" || m["continued"] != true {
		t.Errorf("tab %v", m)
	}
}

// A program that cannot run: open_failed, with the URL printed in the relay's terminal.
func TestAgentOpenFailedPrintsTheURL(t *testing.T) {
	r := newOpenRig(t, true)
	r.runWith = func([]string) error { return fmt.Errorf("no desktop session") }
	c := r.program()
	say(t, c, openMsgOut{"open", testOpenReq()})
	if m := hear(t, c); m["t"] != "error" || m["why"] != "open_failed" {
		t.Errorf("answer %v", m)
	}
	raw := r.runs()[0][len(r.runs()[0])-1]
	if !strings.Contains(r.out.String(), raw) {
		t.Errorf("the relay's terminal shows %q, not the URL", r.out.String())
	}
}

// Each open id is made for one open, used once and good for two minutes.
func TestOpenIDIsSingleUseAndExpires(t *testing.T) {
	r := newOpenRig(t, true)
	c := r.program()
	say(t, c, openMsgOut{"open", testOpenReq()})
	secret, id := fragment(t, r.waitRun(1))
	room := roomOf(t, secret)
	other := r.program()
	say(t, other, openMsgOut{"open", testOpenReq()})
	_, id2 := fragment(t, r.waitRun(2))
	if id == id2 {
		t.Errorf("two opens, one id")
	}
	t1 := r.tab()
	say(t, t1, map[string]any{"t": "open", "v": 1, "id": id, "room": room})
	if m := hear(t, t1); m["t"] != "opened" {
		t.Fatalf("first use %v", m)
	}
	t2 := r.tab()
	say(t, t2, map[string]any{"t": "open", "v": 1, "id": id, "room": room})
	if m := hear(t, t2); m["t"] != "busy" || m["why"] != "expired" {
		t.Errorf("second use %v", m)
	}
	r.advance(openIDLife + time.Second)
	t3 := r.tab()
	say(t, t3, map[string]any{"t": "open", "v": 1, "id": id2, "room": room})
	if m := hear(t, t3); m["t"] != "busy" || m["why"] != "expired" {
		t.Errorf("an old id %v", m)
	}
	// Two minutes less a second is still good.
	third := r.program()
	say(t, third, openMsgOut{"open", testOpenReq()})
	_, id3 := fragment(t, r.waitRun(3))
	r.advance(openIDLife - time.Second)
	t4 := r.tab()
	say(t, t4, map[string]any{"t": "open", "v": 1, "id": id3, "room": room})
	if m := hear(t, t4); m["t"] != "opened" {
		t.Errorf("an id of 1:59 %v", m)
	}
}

// /agent/ takes exactly the relay's Origin and the subprotocol, and an open for its room only.
func TestAgentPageCheck(t *testing.T) {
	r := newOpenRig(t, true)
	host := fmt.Sprintf("127.0.0.1:%d", r.port)
	for _, c := range []struct {
		name string
		h    map[string]string
		want int
	}{
		{"another Origin", map[string]string{"Origin": "https://evil.test", "Sec-WebSocket-Protocol": agentProtocol}, 403},
		{"no Origin", map[string]string{"Sec-WebSocket-Protocol": agentProtocol}, 403},
		{"the Origin with a path", map[string]string{"Origin": testSite + "/", "Sec-WebSocket-Protocol": agentProtocol}, 403},
		{"no subprotocol", map[string]string{"Origin": testSite}, 400},
		{"the adb subprotocol", map[string]string{"Origin": testSite, "Sec-WebSocket-Protocol": adbProtocol}, 400},
		{"the right ones", map[string]string{"Origin": testSite, "Sec-WebSocket-Protocol": agentProtocol}, 101},
	} {
		if got := rawUpgrade(t, r, "/agent/", host, c.h); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
	if res, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/agent/", r.port)); err != nil || res.StatusCode != http.StatusUpgradeRequired {
		t.Errorf("a plain GET: %v %v", res, err)
	}
	c := r.program()
	req := testOpenReq()
	req.Name, req.Lite, req.Screen, req.Fresh = "shopping", true, "480", true
	say(t, c, openMsgOut{"open", req})
	secret, id := fragment(t, r.waitRun(1))
	tab := r.tab()
	say(t, tab, map[string]any{"t": "open", "v": 1, "id": id, "room": strings.Repeat("0", 32)})
	if m := hear(t, tab); m["t"] != "busy" || m["why"] != "expired" {
		t.Errorf("another room %v", m)
	}
	tab2 := r.tab()
	say(t, tab2, map[string]any{"t": "open", "v": 1, "id": id, "room": roomOf(t, secret)})
	m := hear(t, tab2)
	if m["t"] != "opened" || m["fp"] != testFp || m["name"] != "shopping" || m["lite"] != true || m["screen"] != "480" || m["fresh"] != true {
		t.Errorf("a known id with its room: %v", m)
	}
	// A tab that says something else first is cut off.
	tab3 := r.tab()
	say(t, tab3, map[string]any{"t": "claimed", "name": "x", "continued": false})
	if _, _, err := tab3.Read(context.Background()); err == nil {
		t.Errorf("a claim before an open was taken")
	}
}

// The tab's refusal passes to the program as busy, with its reason.
func TestAgentOpenPassesTheTabsRefusal(t *testing.T) {
	for _, why := range []string{"browser_full", "name_taken", "phone_busy"} {
		r := newOpenRig(t, true)
		c := r.program()
		say(t, c, openMsgOut{"open", testOpenReq()})
		secret, id := fragment(t, r.waitRun(1))
		tab := r.tab()
		say(t, tab, map[string]any{"t": "open", "v": 1, "id": id, "room": roomOf(t, secret)})
		hear(t, tab)
		say(t, tab, map[string]any{"t": "refused", "why": why})
		if m := hear(t, c); m["t"] != "tab" || m["state"] != "busy" || m["why"] != why {
			t.Errorf("%s: %v", why, m)
		}
	}
}

// No tab in the wait: waiting; a tab that came and never claimed: busy expired.
func TestAgentOpenTabWaiting(t *testing.T) {
	r := newOpenRig(t, true)
	r.ao.tabWait = 150 * time.Millisecond
	c := r.program()
	say(t, c, openMsgOut{"open", testOpenReq()})
	if m := hear(t, c); m["t"] != "tab" || m["state"] != "waiting" {
		t.Errorf("no tab: %v", m)
	}
	c2 := r.program()
	say(t, c2, openMsgOut{"open", testOpenReq()})
	secret, id := fragment(t, r.waitRun(2))
	tab := r.tab()
	say(t, tab, map[string]any{"t": "open", "v": 1, "id": id, "room": roomOf(t, secret)})
	hear(t, tab)
	if m := hear(t, c2); m["t"] != "tab" || m["state"] != "busy" || m["why"] != "expired" {
		t.Errorf("a tab that did not claim: %v", m)
	}
}

// A name that another program is opening is phone_busy, whatever its case and spaces.
func TestAgentOpenSameNameIsPhoneBusy(t *testing.T) {
	r := newOpenRig(t, true)
	a, b := r.program(), r.program()
	req := testOpenReq()
	req.Name = "Shopping"
	say(t, a, openMsgOut{"open", req})
	r.waitRun(1)
	req.Name = " shopping "
	say(t, b, openMsgOut{"open", req})
	if m := hear(t, b); m["t"] != "tab" || m["state"] != "busy" || m["why"] != "phone_busy" {
		t.Errorf("answer %v", m)
	}
	if len(r.runs()) != 1 {
		t.Errorf("%d runs", len(r.runs()))
	}
}

// decodeToTab is the page's reading of the relay's answers on /agent/ (the Go side is the relay's encoder).
func decodeToTab(text []byte) (any, error) {
	m, err := parseObj(text, ctlMax)
	if err != nil {
		return nil, err
	}
	t, _ := m.str("t")
	switch t {
	case "opened":
		o := openedMsg{T: t}
		var e [6]error
		o.Name, e[0] = m.str("name")
		if e[0] == nil && o.Name != "" && !phoneNameRe.MatchString(o.Name) {
			e[0] = refuse("name is not a phone's name")
		}
		o.Fresh, e[1] = m.boolean("fresh")
		o.Android, e[2] = m.oneOf("android", androids)
		o.Lite, e[3] = m.boolean("lite")
		o.Screen, e[4] = m.oneOf("screen", openScreens)
		o.Fp, e[5] = m.str("fp")
		if e[5] == nil && !fpRe.MatchString(o.Fp) {
			e[5] = refuse("fp is not a fingerprint")
		}
		if o.Lite && o.Android != "17" {
			e[3] = refuse("lite is for Android 17")
		}
		if err := firstErr(e[:]...); err != nil {
			return nil, err
		}
		return o, nil
	case "busy":
		why, err := m.oneOf("why", []string{"expired"})
		if err != nil {
			return nil, err
		}
		return busyMsg{t, why}, nil
	}
	return nil, refuse("a message of an unknown type")
}

var _ = bytes.Equal
