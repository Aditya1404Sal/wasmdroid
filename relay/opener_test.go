// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// chain is a program's Opened, the relay's open check and the test room, with a stand-in for the browser tab: the
// program the relay runs is the tab (what its URL carries, over /agent/ and then the room).
type chain struct {
	t   *testing.T
	rm  *testRoom
	rig *openRig
	op  *Opened
	dir string

	mu      sync.Mutex
	refuse  string        // the tab refuses with this reason
	claim   time.Duration // before its claimed
	room    time.Duration // after claimed, before it opens the room
	start   bool          // the phone's machine does not run when its link is up
	noRoom  bool          // the tab claims its phone and never opens the room
	name    string        // the name it claims when the program gave none
	skip    bool          // no tab checks in
	pages   []*testPage
	onClose func(p *testPage, save bool)
	opens   []map[string]any
}

func newChain(t *testing.T, allow bool) *chain {
	t.Helper()
	rm := newTestRoom(t)
	rig := newOpenRig(t, allow)
	dir := t.TempDir()
	if _, _, err := writeTokenAs(dir, rig.port, rig.token); err != nil {
		t.Fatal(err)
	}
	ch := &chain{t: t, rm: rm, rig: rig, dir: dir, name: "quiet-fern-07"}
	link := testLink(rm)
	ch.op = &Opened{Link: link, Port: rig.port, Dir: dir}
	ch.op.times = openTimes{dial: 2 * time.Second, say: 2 * time.Second, wait: 3 * time.Second, start: 20 * time.Second}
	rig.runWith = ch.browser
	return ch
}

// browser is the tab: it reads the URL the relay's program was given.
func (ch *chain) browser(argv []string) error {
	raw := argv[len(argv)-1]
	ch.mu.Lock()
	skip := ch.skip
	ch.mu.Unlock()
	if skip {
		return nil
	}
	go ch.tab(raw)
	return nil
}

func (ch *chain) tab(raw string) {
	t := ch.t
	secret, id := fragment(t, raw)
	ch.mu.Lock()
	refuse, claim, room, name, start, noRoom := ch.refuse, ch.claim, ch.room, ch.name, ch.start, ch.noRoom
	ch.mu.Unlock()
	c, _, err := websocket.Dial(context.Background(), ch.rig.wsURL("/agent/"), &websocket.DialOptions{
		Subprotocols: []string{agentProtocol}, HTTPHeader: http.Header{"Origin": {testSite}}})
	if err != nil {
		t.Errorf("the tab: %v", err)
		return
	}
	defer c.CloseNow()
	say(t, c, map[string]any{"t": "open", "v": 1, "id": id, "room": roomOf(t, secret)})
	m := hear(t, c)
	ch.mu.Lock()
	ch.opens = append(ch.opens, m)
	ch.mu.Unlock()
	if m["t"] != "opened" {
		return
	}
	time.Sleep(claim)
	if refuse != "" {
		say(t, c, map[string]any{"t": "refused", "why": refuse})
		return
	}
	continued := false
	if s, _ := m["name"].(string); s != "" {
		name = s
	}
	say(t, c, map[string]any{"t": "claimed", "name": name, "continued": continued})
	c.Close(websocket.StatusNormalClosure, "")
	if noRoom {
		return
	}
	time.Sleep(room)
	fp, _ := m["fp"].(string)
	pg := newTestPageWith(t, ch.rm, secret, nil, func(p *testPage) {
		p.autoAccept, p.vouched, p.name, p.opened, p.onClose, p.starting = true, fp, name, true, ch.onClose, start
	})
	ch.mu.Lock()
	ch.pages = append(ch.pages, pg)
	ch.mu.Unlock()
}

// set changes the stand-in tab's behaviour between calls.
func (ch *chain) set(f func()) {
	ch.mu.Lock()
	defer ch.mu.Unlock()
	f()
}

func (ch *chain) page(i int) *testPage {
	ch.t.Helper()
	within(ch.t, 10*time.Second, "the tab's page", func() bool {
		ch.mu.Lock()
		defer ch.mu.Unlock()
		return len(ch.pages) > i
	})
	ch.mu.Lock()
	defer ch.mu.Unlock()
	return ch.pages[i]
}

func openArgs(m map[string]any) json.RawMessage {
	b, _ := json.Marshal(m)
	return b
}

func (ch *chain) open(args map[string]any) (json.RawMessage, Phone, *AgentErr) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return ch.op.Open(ctx, openArgs(args), nil)
}

func ready(t *testing.T, data json.RawMessage, ph Phone, err *AgentErr) Phone {
	t.Helper()
	if err != nil || ph == nil {
		t.Fatalf("open: %s %v %v", data, ph, err)
	}
	return ph
}

func code(err *AgentErr) string {
	if err == nil {
		return ""
	}
	return err.Code
}

// open_phone opens the tab through the relay, the tab claims, the program joins the room and the person's page
// accepts it by itself: ready with the phone, which this program holds as an opened one.
func TestOpenPhoneReady(t *testing.T) {
	ch := newChain(t, true)
	ok, aerr := ch.op.Allowed(context.Background())
	if !ok || aerr != nil {
		t.Fatalf("allowed %v %v", ok, aerr)
	}
	data, ph, err := ch.open(map[string]any{"name": "shopping", "android": "17", "lite": true, "screen": "480p"})
	ready(t, data, ph, err)
	var d struct {
		State     string
		Name      string
		Continued bool
	}
	json.Unmarshal(data, &d)
	if d.State != "ready" || d.Name != "shopping" || d.Continued {
		t.Errorf("answer %s", data)
	}
	if r := ph.Row(); r.Via != "opened" || r.Name != "shopping" || r.State != "ready" {
		t.Errorf("row %+v", r)
	}
	// What the relay's program got: the URL's facts, and not the name.
	raw := ch.rig.runs()[0]
	url := raw[len(raw)-1]
	if !strings.Contains(url, "android=17&new=1&agent=1&screen=480&lite=1") || strings.Contains(url, "shopping") {
		t.Errorf("url %s", url)
	}
	if got, err := callOn(ph, "snapshot"); err != nil || got != `{"tool":"snapshot"}` {
		t.Errorf("a call: %s %v", got, err)
	}
	// open_phone of the same name gives the phone it holds, with its own continued; fresh with that name is name_taken.
	d2, ph2, err2 := ch.open(map[string]any{"name": "Shopping"})
	if ph2 != ph || err2 != nil || !strings.Contains(string(d2), `"continued":false`) {
		t.Errorf("again %s %v %v", d2, ph2, err2)
	}
	if d3, ph3, err3 := ch.open(map[string]any{"name": "shopping", "fresh": true}); ph3 != nil || code(err3) != "name_taken" {
		t.Errorf("fresh %s %v %v", d3, ph3, err3)
	}
	if n := len(ch.rig.runs()); n != 1 {
		t.Errorf("%d tabs", n)
	}
}

func callOn(ph Phone, tool string) (string, *AgentErr) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	d, _, err := ph.Call(ctx, tool, json.RawMessage(`{}`), nil)
	return string(d), err
}

// No name: the page makes one up, and the answer says it.
func TestOpenPhoneMadeUpName(t *testing.T) {
	ch := newChain(t, true)
	data, ph, err := ch.open(map[string]any{})
	ready(t, data, ph, err)
	if ph.Row().Name != "quiet-fern-07" || !strings.Contains(string(data), `"name":"quiet-fern-07"`) {
		t.Errorf("answer %s row %+v", data, ph.Row())
	}
}

// At most four phones opened by one program: the fifth is browser_full and no tab opens.
func TestOpenPhoneAtMostFour(t *testing.T) {
	ch := newChain(t, true)
	for i := range openPhonesMax {
		data, ph, err := ch.open(map[string]any{"name": "phone " + strconv.Itoa(i)})
		ready(t, data, ph, err)
	}
	_, ph, err := ch.open(map[string]any{"name": "one too many"})
	if ph != nil || code(err) != "browser_full" {
		t.Errorf("fifth: %v %v", ph, err)
	}
	if n := len(ch.rig.runs()); n != openPhonesMax {
		t.Errorf("%d tabs", n)
	}
}

// A busy browser and a taken name tell the AI what the page meant, with and without fresh.
func TestOpenPhoneRefusalTexts(t *testing.T) {
	for _, c := range []struct {
		why   string
		fresh bool
		text  string
	}{
		{"browser_full", false, "the person's browser runs as many phones as it can (8 in all, or 4 that agents opened): close_phone one of yours, or ask your user to close a tab"},
		{"browser_full", true, "the person's browser runs as many phones as it can (8 in all, or 4 that agents opened): close_phone one of yours, or ask your user to close a tab"},
		{"name_taken", false, "that name belongs to a phone of the person's, or to one this browser cannot continue: choose another name"},
		{"name_taken", true, "a phone of that name exists and you asked for a new one: use another name, or open_phone it without fresh to continue it"},
	} {
		ch := newChain(t, true)
		ch.set(func() { ch.refuse = c.why })
		_, ph, err := ch.open(map[string]any{"name": "shopping", "fresh": c.fresh})
		if ph != nil || code(err) != c.why || err.Text != c.text {
			t.Errorf("%s fresh %v: %v %v", c.why, c.fresh, ph, err)
		}
	}
}

// The page's refusals pass through the relay as they are; a version the page does not serve is bad_target.
func TestOpenPhoneRefusedByThePage(t *testing.T) {
	for _, why := range []string{"name_taken", "browser_full", "phone_busy", "bad_target"} {
		ch := newChain(t, true)
		ch.set(func() { ch.refuse = why })
		_, ph, err := ch.open(map[string]any{"name": "shopping", "android": "16"})
		if ph != nil || code(err) != why {
			t.Errorf("%s: %v %v", why, ph, err)
		}
		if why == "bad_target" && err.Text != "this browser's page does not serve Android 16: ask for a version it serves" {
			t.Errorf("bad_target text %q", err.Text)
		}
		// The refused open is over: the next one is a new tab.
		ch.set(func() { ch.refuse = "" })
		data, ph, err := ch.open(map[string]any{"name": "shopping"})
		ready(t, data, ph, err)
		if n := len(ch.rig.runs()); n != 2 {
			t.Errorf("%s: %d tabs", why, n)
		}
	}
}

// open_phone called again while the phone starts waits on the same open: one tab, one phone.
func TestOpenPhoneTwiceWhileStarting(t *testing.T) {
	ch := newChain(t, true)
	ch.set(func() { ch.room = 600 * time.Millisecond })
	type res struct {
		data json.RawMessage
		ph   Phone
		err  *AgentErr
	}
	got := make(chan res, 2)
	for range 2 {
		go func() {
			d, ph, err := ch.open(map[string]any{"name": "shopping"})
			got <- res{d, ph, err}
		}()
		time.Sleep(100 * time.Millisecond)
	}
	a, b := <-got, <-got
	ready(t, a.data, a.ph, a.err)
	ready(t, b.data, b.ph, b.err)
	if a.ph != b.ph {
		t.Errorf("two phones")
	}
	if n := len(ch.rig.runs()); n != 1 {
		t.Errorf("%d tabs", n)
	}
}

// A phone that is not ready in the wait answers starting with the name, and the next call waits on the same open.
func TestOpenPhoneStartingThenReady(t *testing.T) {
	ch := newChain(t, true)
	ch.op.times.wait = 300 * time.Millisecond
	ch.set(func() { ch.room = 1200 * time.Millisecond })
	var progress []string
	ctx := context.Background()
	data, ph, err := ch.op.Open(ctx, openArgs(map[string]any{"name": "shopping"}), func(s string) { progress = append(progress, s) })
	if ph != nil || err != nil || !strings.Contains(string(data), `"state":"starting"`) || !strings.Contains(string(data), `"name":"shopping"`) {
		t.Fatalf("first %s %v %v", data, ph, err)
	}
	if len(progress) == 0 {
		t.Errorf("no progress")
	}
	ch.op.times.wait = 5 * time.Second
	data, ph, err = ch.op.Open(ctx, openArgs(map[string]any{"name": "shopping"}), nil)
	ready(t, data, ph, err)
	if n := len(ch.rig.runs()); n != 1 {
		t.Errorf("%d tabs", n)
	}
}

// The tab's link is up before its machine runs (state starting): open_phone answers starting until the page's state
// says it runs, then ready.
func TestOpenPhoneReadyOnlyWhenItRuns(t *testing.T) {
	ch := newChain(t, true)
	ch.set(func() { ch.start = true })
	ch.op.times.wait = 500 * time.Millisecond
	data, ph, err := ch.open(map[string]any{"name": "shopping"})
	if ph != nil || err != nil || !strings.Contains(string(data), `"state":"starting"`) {
		t.Fatalf("first %s %v %v", data, ph, err)
	}
	pg := ch.page(0)
	pg.await("phone")
	time.Sleep(300 * time.Millisecond)
	data, ph, err = ch.open(map[string]any{"name": "shopping"})
	if ph != nil || err != nil || !strings.Contains(string(data), `"state":"starting"`) {
		t.Fatalf("with its link up %s %v %v", data, ph, err)
	}
	pg.ran()
	ch.op.times.wait = 5 * time.Second
	data, ph, err = ch.open(map[string]any{"name": "shopping"})
	ready(t, data, ph, err)
	if r := ph.Row(); r.State != "ready" {
		t.Errorf("row %+v", r)
	}
}

// A phone that could not continue from its save: the page ends the link with bye ended before it ran, and open_phone
// answers open_failed with what to do. Another end before it ran gets open_phone's text, not a link's.
func TestOpenPhoneEndedBeforeItRan(t *testing.T) {
	for _, c := range []struct{ why, code, text string }{
		{"ended", "open_failed", "the phone shopping could not continue from its save in the tab: open a new phone with another name, or ask your user to look at the tab"},
		{"tab", "link_ended", "the phone's tab ended its link before the phone ran: call open_phone again, or ask your user to look at the tab"},
	} {
		t.Run(c.why, func(t *testing.T) {
			ch := newChain(t, true)
			ch.set(func() { ch.start = true })
			ch.op.times.wait = 500 * time.Millisecond
			if _, ph, err := ch.open(map[string]any{"name": "shopping"}); ph != nil || err != nil {
				t.Fatalf("first %v %v", ph, err)
			}
			pg := ch.page(0)
			pg.await("phone")
			pg.endLink(c.why)
			ch.op.times.wait = 5 * time.Second
			_, ph, err := ch.open(map[string]any{"name": "shopping"})
			if ph != nil || code(err) != c.code || err.Text != c.text {
				t.Fatalf("%v %+v", ph, err)
			}
		})
	}
}

// The room's first-join 4404 until the tab opened it is tried again at the interval, and only here.
func TestOpenPhoneRetriesTheRoomEvery5s(t *testing.T) {
	if linkDefaults.retry != 5*time.Second {
		t.Errorf("the default interval %v", linkDefaults.retry)
	}
	ch := newChain(t, true)
	ch.set(func() { ch.room = 600 * time.Millisecond })
	data, ph, err := ch.open(map[string]any{"name": "shopping"})
	ready(t, data, ph, err)
	joins := ch.rm.agentConnects()
	if joins < 4 || joins > 20 {
		t.Errorf("%d joins while the room was not there (every %v)", joins, fastTimes.retry)
	}
}

// A tab that claimed its phone and never opens the room: the joins stop after the tab's time (2 minutes), and
// open_phone answers tab_waiting.
func TestOpenPhoneRoomNeverOpened(t *testing.T) {
	ch := newChain(t, true)
	ch.set(func() { ch.noRoom = true })
	ch.op.Link.times.tabRoom = 500 * time.Millisecond
	_, ph, err := ch.open(map[string]any{"name": "shopping"})
	if ph != nil || code(err) != "tab_waiting" || err.Text != "the new tab did not open its link within 2 minutes: ask your user to look at the tab, then call open_phone again" {
		t.Fatalf("%v %+v", ph, err)
	}
	joins := ch.rm.agentConnects()
	if want := int(500 * time.Millisecond / fastTimes.retry); joins != want {
		t.Errorf("%d joins, want %d", joins, want)
	}
	time.Sleep(10 * fastTimes.retry)
	if n := ch.rm.agentConnects(); n != joins {
		t.Errorf("%d joins after the end, %d before", n, joins)
	}
}

// open_phone's whole start has its limit (15 minutes): then tab_waiting with its own text, and the room's joins stop.
func TestOpenPhoneStartLimit(t *testing.T) {
	ch := newChain(t, true)
	ch.set(func() { ch.noRoom = true })
	ch.op.times.start = time.Second
	_, ph, err := ch.open(map[string]any{"name": "shopping"})
	if ph != nil || code(err) != "tab_waiting" || err.Text != "the phone's tab did not connect within 15 minutes: ask your user to look at it" {
		t.Fatalf("%v %+v", ph, err)
	}
	time.Sleep(2 * fastTimes.retry)
	joins := ch.rm.agentConnects()
	time.Sleep(10 * fastTimes.retry)
	if n := ch.rm.agentConnects(); n != joins {
		t.Errorf("%d joins after the end, %d before", n, joins)
	}
}

// A tab that does not check in: tab_waiting, and the open is kept for the next call until the relay gave it up.
func TestOpenPhoneTabWaiting(t *testing.T) {
	ch := newChain(t, true)
	ch.set(func() { ch.skip = true })
	ch.op.times.wait = 200 * time.Millisecond
	ch.rig.ao.tabWait = 600 * time.Millisecond
	_, ph, err := ch.open(map[string]any{"name": "shopping"})
	if ph != nil || code(err) != "tab_waiting" {
		t.Fatalf("first %v %v", ph, err)
	}
	// The same open is waited on: no second tab.
	_, _, err = ch.open(map[string]any{"name": "shopping"})
	if code(err) != "tab_waiting" || len(ch.rig.runs()) != 1 {
		t.Errorf("second %v, %d tabs", err, len(ch.rig.runs()))
	}
	// The relay gave it up: the next call opens a new tab.
	time.Sleep(900 * time.Millisecond)
	ch.set(func() { ch.skip = false })
	ch.op.times.wait = 5 * time.Second
	data, ph, err := ch.open(map[string]any{"name": "shopping"})
	ready(t, data, ph, err)
	if n := len(ch.rig.runs()); n != 2 {
		t.Errorf("%d tabs", n)
	}
}

// Without the allowance: not_allowed from Allowed and from open, and nothing runs.
func TestOpenPhoneWithoutTheAllowance(t *testing.T) {
	ch := newChain(t, false)
	if ok, err := ch.op.Allowed(context.Background()); ok || err != nil {
		t.Errorf("allowed %v %v", ok, err)
	}
	_, ph, err := ch.open(map[string]any{"name": "shopping"})
	if ph != nil || code(err) != "not_allowed" || len(ch.rig.runs()) != 0 {
		t.Errorf("open %v %v, %d tabs", ph, err, len(ch.rig.runs()))
	}
}

// A program that could not run: open_failed.
func TestOpenPhoneOpenFailed(t *testing.T) {
	ch := newChain(t, true)
	ch.rig.runWith = func([]string) error { return fmt.Errorf("no browser") }
	_, ph, err := ch.open(map[string]any{"name": "shopping"})
	if ph != nil || code(err) != "open_failed" {
		t.Errorf("%v %v", ph, err)
	}
}

// A name by v11's rule; a lite phone is Android 17's: bad_target with the rule, and no tab. The relay's own check of
// the same rules answers the same.
func TestOpenPhoneChecksTheName(t *testing.T) {
	const nameRule = "a phone's name is 1 to 40 letters, digits, spaces, dashes and underscores, not only spaces: choose another name"
	const liteRule = "a lite phone is Android 17 only: set android to 17 or lite to false"
	const liteScreenRule = "a lite phone runs at 480p only: leave screen out or ask for 480p"
	ch := newChain(t, true)
	for _, c := range []struct {
		args map[string]any
		text string
	}{
		{map[string]any{"name": "shop@17"}, nameRule},
		{map[string]any{"name": "a\nb"}, nameRule},
		{map[string]any{"name": "   "}, nameRule},
		{map[string]any{"android": "16", "lite": true}, liteRule},
		{map[string]any{"android": "15", "lite": true}, liteRule},
	} {
		_, ph, err := ch.open(c.args)
		if ph != nil || code(err) != "bad_target" || err.Text != c.text {
			t.Errorf("%v: %v %+v", c.args, ph, err)
		}
	}
	if len(ch.rig.runs()) != 0 {
		t.Errorf("a tab opened")
	}
	// The relay refuses what the program's own check would (error bad): the same code, the rules named.
	p := &pendingOpen{o: ch.op, changed: make(chan struct{})}
	req := openReq{V: openV, Android: "16", Lite: true, Screen: "1080"}
	if r := ch.op.open(context.Background(), p, req); r != nil || code(p.err) != "bad_target" || p.err.Text != nameRule+"; "+liteRule+"; "+liteScreenRule {
		t.Errorf("the relay's check: %+v", p.err)
	}
	// A lite phone of Android 17 at another screen is the relay's refusal too, and the AI is told the rules.
	p = &pendingOpen{o: ch.op, changed: make(chan struct{})}
	req = openReq{V: openV, Android: "17", Lite: true, Screen: "1080"}
	if r := ch.op.open(context.Background(), p, req); r != nil || code(p.err) != "bad_target" || p.err.Text != nameRule+"; "+liteRule+"; "+liteScreenRule {
		t.Errorf("the relay's check of lite at 1080: %+v", p.err)
	}
}

// A lite phone runs at 480p: lite with another screen is bad_target and opens no tab; lite with no screen asked opens
// a 480p tab; a full phone with no screen asked is 720p.
func TestOpenPhoneLiteIs480p(t *testing.T) {
	const liteScreenRule = "a lite phone runs at 480p only: leave screen out or ask for 480p"
	ch := newChain(t, true)
	for _, screen := range []string{"1440p", "1080p", "720p"} {
		_, ph, err := ch.open(map[string]any{"name": "small " + screen, "lite": true, "screen": screen})
		if ph != nil || code(err) != "bad_target" || err.Text != liteScreenRule {
			t.Errorf("%s: %v %+v", screen, ph, err)
		}
	}
	if n := len(ch.rig.runs()); n != 0 {
		t.Fatalf("%d tabs opened", n)
	}
	data, ph, err := ch.open(map[string]any{"name": "small", "lite": true})
	ready(t, data, ph, err)
	urls := ch.rig.runs()
	if url := urls[0][len(urls[0])-1]; !strings.Contains(url, "android=17&new=1&agent=1&screen=480&lite=1&") {
		t.Errorf("lite with no screen: %s", url)
	}
	data, ph, err = ch.open(map[string]any{"name": "big", "lite": false})
	ready(t, data, ph, err)
	urls = ch.rig.runs()
	if url := urls[1][len(urls[1])-1]; !strings.Contains(url, "android=17&new=1&agent=1&screen=720&") || strings.Contains(url, "lite=1") {
		t.Errorf("no lite: %s", url)
	}
}

// An old relay (v0.0.2) answers 403 to the program's upgrade and 426 to a plain request; a new one with another
// version is old too; a port nobody listens on is no relay.
func TestOpenOldRelay(t *testing.T) {
	serve := func(h http.HandlerFunc) int {
		s := httptest.NewServer(h)
		t.Cleanup(s.Close)
		return s.Listener.Addr().(*net.TCPAddr).Port
	}
	old := func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Upgrade") == "" {
			w.WriteHeader(http.StatusUpgradeRequired)
			return
		}
		http.Error(w, "Forbidden", http.StatusForbidden)
	}
	run := func(port int, token string) *AgentErr {
		dir := t.TempDir()
		if token != "" {
			if _, _, err := writeTokenAs(dir, port, token); err != nil {
				t.Fatal(err)
			}
		}
		op := &Opened{Link: &Link{Origin: testSite}, Port: port, Dir: dir}
		op.times = openTimes{dial: time.Second, say: time.Second, wait: time.Second, start: time.Second}
		_, err := op.Allowed(context.Background())
		_, _, err2 := op.Open(context.Background(), openArgs(map[string]any{}), nil)
		if code(err) != code(err2) {
			t.Errorf("Allowed %v, Open %v", err, err2)
		}
		return err
	}
	// No token file may also be a relay with another WASMDROID_RELAY_DIR: the text says so.
	if err := run(serve(old), ""); code(err) != "relay_old" || !strings.HasSuffix(err.Text, "; or the relay was started with WASMDROID_RELAY_DIR: start it without, or give your AI client the same WASMDROID_RELAY_DIR") {
		t.Errorf("a port with no token file: %v", err)
	}
	if err := run(serve(old), strings.Repeat("ab", 32)); code(err) != "relay_old" || strings.Contains(err.Text, "WASMDROID_RELAY_DIR") {
		t.Errorf("an old relay's 403: %v", err)
	}
	if err := run(freeTCPPort(t), ""); code(err) != "relay_not_running" {
		t.Errorf("no listener, no token: %v", err)
	}
	if err := run(freeTCPPort(t), strings.Repeat("ab", 32)); code(err) != "relay_not_running" {
		t.Errorf("no listener, a stale token: %v", err)
	}
	// A relay of another version.
	other := newOpenRig(t, true)
	other.ao.version = "9.9.9"
	dir := t.TempDir()
	writeTokenAs(dir, other.port, other.token)
	op := &Opened{Link: &Link{Origin: testSite}, Port: other.port, Dir: dir}
	if _, err := op.Allowed(context.Background()); code(err) != "relay_old" {
		t.Errorf("another version: %v", err)
	}
	// A relay that has a token file but runs without the allowance still answers.
	if err := run(other.port, other.token); code(err) != "relay_old" {
		t.Errorf("another version, Open: %v", err)
	}
}

// The relay stops while it opens the tab (its socket drops after the program's open): tab_waiting when the port still
// answers (a relay started again), relay_not_running when it refuses; never open_failed.
func TestOpenRelayGoneDuringTheOpen(t *testing.T) {
	for _, c := range []struct {
		name string
		gone bool // the port refuses after the drop
		want string
	}{{"the port answers", false, "tab_waiting"}, {"the port refuses", true, "relay_not_running"}} {
		t.Run(c.name, func(t *testing.T) {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{openProtocol}})
				if err != nil {
					return
				}
				defer ws.CloseNow()
				ctx := context.Background()
				if _, _, err := ws.Read(ctx); err != nil {
					return
				}
				ws.Write(ctx, websocket.MessageText, encodeWire(welcomeMsg{"welcome", relayVersion, true}))
				if _, _, err := ws.Read(ctx); err != nil {
					return
				}
				if c.gone {
					ln.Close()
				}
			})}
			go srv.Serve(ln)
			t.Cleanup(func() { srv.Close() })
			port := ln.Addr().(*net.TCPAddr).Port
			dir := t.TempDir()
			if _, _, err := writeTokenAs(dir, port, strings.Repeat("ab", 32)); err != nil {
				t.Fatal(err)
			}
			op := &Opened{Link: &Link{Origin: testSite, tune: loopbackPion, times: fastTimes}, Port: port, Dir: dir}
			op.times = openTimes{dial: time.Second, say: time.Second, wait: 5 * time.Second, start: 10 * time.Second}
			_, ph, aerr := op.Open(context.Background(), openArgs(map[string]any{"name": "shopping"}), nil)
			if ph != nil || code(aerr) != c.want {
				t.Fatalf("%v %v", ph, aerr)
			}
			if c.want == "tab_waiting" && !strings.Contains(aerr.Text, "the relay stopped while it opened the tab") {
				t.Errorf("text %q", aerr.Text)
			}
		})
	}
}

// close_phone of an opened phone: ctl close, then the page's closed and the tab's end.
func TestClosePhoneOpened(t *testing.T) {
	for _, c := range []struct {
		name  string
		onEnd func(p *testPage)
		want  string
	}{
		{"the tab closes", func(p *testPage) { p.close() }, `{"saved":true,"tab":"closed"}`},
		{"the tab stays", func(p *testPage) { p.ctlSend(bareMsg{"left-open"}) }, `{"saved":true,"tab":"left open"}`},
		{"nothing within the wait", func(p *testPage) {}, `{"saved":true,"tab":"left open"}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			ch := newChain(t, true)
			ch.onClose = func(p *testPage, save bool) {
				p.ctlSend(closedMsg{"closed", save})
				time.Sleep(100 * time.Millisecond)
				c.onEnd(p)
			}
			data, ph, err := ch.open(map[string]any{"name": "shopping"})
			ready(t, data, ph, err)
			pg := ch.page(0)
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			start := time.Now()
			got, aerr := ph.Close(ctx, true)
			if aerr != nil || string(got) != c.want {
				t.Fatalf("close: %s %v, want %s", got, aerr, c.want)
			}
			if time.Since(start) > 5*time.Second {
				t.Errorf("close took %v", time.Since(start))
			}
			within(t, 3*time.Second, "the page got close", func() bool { return containsStr(pg.got(), "close") })
			// The phone is let go: its calls end.
			if _, err := callOn(ph, "snapshot"); err == nil {
				t.Errorf("a call after close")
			}
		})
	}
}

func containsStr(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// save false goes to the page as it is.
func TestClosePhoneOpenedWithoutSave(t *testing.T) {
	ch := newChain(t, true)
	ch.onClose = func(p *testPage, save bool) {
		p.ctlSend(closedMsg{"closed", save})
		time.Sleep(100 * time.Millisecond)
		p.close()
	}
	data, ph, err := ch.open(map[string]any{"name": "shopping"})
	ready(t, data, ph, err)
	got, aerr := ph.Close(context.Background(), false)
	if aerr != nil || string(got) != `{"saved":false,"tab":"closed"}` {
		t.Errorf("close: %s %v", got, aerr)
	}
}

// Closing an opened phone needs the allowance: a relay that runs without it answers not_allowed, and the phone stays.
func TestClosePhoneOpenedNeedsTheAllowance(t *testing.T) {
	ch := newChain(t, true)
	data, ph, err := ch.open(map[string]any{"name": "shopping"})
	ready(t, data, ph, err)
	ch.rig.ao.mu.Lock()
	ch.rig.ao.Allow = false
	ch.rig.ao.mu.Unlock()
	_, aerr := ph.Close(context.Background(), true)
	if code(aerr) != "not_allowed" {
		t.Errorf("close: %v", aerr)
	}
	pg := ch.page(0)
	if containsStr(pg.got(), "close") {
		t.Errorf("the page got a close")
	}
	if _, err := callOn(ph, "snapshot"); err != nil {
		t.Errorf("the phone after a refused close: %v", err)
	}
}

// The program writes nothing and the relay writes only its token file.
func TestNothingOnDiskButTheToken(t *testing.T) {
	work, tmp := t.TempDir(), t.TempDir()
	old, _ := os.Getwd()
	os.Chdir(work)
	t.Cleanup(func() { os.Chdir(old) })
	t.Setenv("TMPDIR", tmp)
	ch := newChain(t, true)
	ch.onClose = func(p *testPage, save bool) {
		p.ctlSend(closedMsg{"closed", save})
		time.Sleep(100 * time.Millisecond)
		p.close()
	}
	data, ph, err := ch.open(map[string]any{"name": "shopping"})
	ready(t, data, ph, err)
	callOn(ph, "snapshot")
	cctx, ccancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer ccancel()
	ph.Close(cctx, true)
	if got := names(t, ch.dir); len(got) != 1 || got[0] != "agent-"+strconv.Itoa(ch.rig.port)+".token" {
		t.Errorf("the relay's folder %q", got)
	}
	for _, d := range []string{work, tmp} {
		if got := names(t, d); len(got) != 0 {
			t.Errorf("%s holds %q", filepath.Base(d), got)
		}
	}
}

// Nothing given opens a lite 17 at 480p; lite false opens 720p; 16 and 15 open 720p, and lite on them is bad_target.
func TestOpenPhoneDefaults(t *testing.T) {
	const liteRule = "a lite phone is Android 17 only: set android to 17 or lite to false"
	for _, c := range []struct {
		args map[string]any
		want string
		lite bool
	}{
		{map[string]any{"name": "d0"}, "android=17&new=1&agent=1&screen=480&lite=1&", true},
		{map[string]any{"name": "d1", "lite": false}, "android=17&new=1&agent=1&screen=720&", false},
		{map[string]any{"name": "d2", "android": "16"}, "android=16&new=1&agent=1&screen=720&", false},
		{map[string]any{"name": "d3", "android": "15"}, "android=15&new=1&agent=1&screen=720&", false},
		{map[string]any{"name": "d4", "screen": "1080p"}, "android=17&new=1&agent=1&screen=1080&", false},
		{map[string]any{"name": "d6", "screen": "720p"}, "android=17&new=1&agent=1&screen=720&", false},
	} {
		// A fresh chain per case: one program may hold four phones at most.
		ch := newChain(t, true)
		data, ph, err := ch.open(c.args)
		ready(t, data, ph, err)
		urls := ch.rig.runs()
		url := urls[0][len(urls[0])-1]
		if !strings.Contains(url, c.want) || strings.Contains(url, "lite=1") == !c.lite {
			t.Errorf("%v: %s", c.args, url)
		}
	}
	ch := newChain(t, true)
	n := len(ch.rig.runs())
	_, ph, err := ch.open(map[string]any{"name": "d5", "android": "16", "lite": true})
	if ph != nil || code(err) != "bad_target" || err.Text != liteRule {
		t.Errorf("16 with lite: %v %+v", ph, err)
	}
	if len(ch.rig.runs()) != n {
		t.Errorf("a tab opened")
	}
}
