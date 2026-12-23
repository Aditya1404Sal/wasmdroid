// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/pion/ice/v4"
	"github.com/pion/webrtc/v4"
)

// testSecret is a made-up link secret ("test link secret").
const testSecret = "dGVzdCBsaW5rIHNlY3JldA"

// loopbackPion keeps pion on 127.0.0.1 and off mDNS, so the tests touch no network.
func loopbackPion(se *webrtc.SettingEngine) {
	se.SetIncludeLoopbackCandidate(true)
	se.SetIPFilter(func(ip net.IP) bool { return ip.IsLoopback() })
	se.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeUDP4})
	se.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled)
}

// fastTimes are the link's waits, shortened.
var fastTimes = linkTimes{
	roomPing: 30 * time.Second,
	back:     []time.Duration{20 * time.Millisecond, 40 * time.Millisecond, 80 * time.Millisecond, 160 * time.Millisecond, 320 * time.Millisecond},
	noPath:   time.Second,
	lost:     time.Second,
	letGo:    2 * time.Second,
	unstable: 500 * time.Millisecond,
	gone:     300 * time.Millisecond,
	keep:     time.Minute,
	flush:    time.Second,
	settle:   300 * time.Millisecond,
	retry:    50 * time.Millisecond,
	tabRoom:  5 * time.Second,
}

// testLink is a program's Linker for the test room, its pion on loopback.
func testLink(rm *testRoom) *Link {
	return &Link{Origin: rm.srv.URL, tune: loopbackPion, times: fastTimes}
}

func linkOf(rm *testRoom, secret string) string { return rm.srv.URL + "/ai#ai=" + secret }

// testPage is the person's tab in the tests: pion as the offerer, with the page's MACs and its hold rules (the answer
// is applied and candidates go only after Accept; an agent accepted in this link's life is approved at once).
type testPage struct {
	t    *testing.T
	rm   *testRoom
	k    keys
	url  string
	api  *webrtc.API
	cert webrtc.Certificate
	fp   string

	autoAccept bool   // Accept as soon as the words are there
	noApply    bool   // never apply the answer: no path
	name       string // the phone's name; "" is shopping
	opened     bool   // the phone was opened by an agent
	vouched    string // accept by itself only the agent with this fingerprint ("" accepts any)
	onClose    func(p *testPage, save bool)
	phoneV     int64 // the phone's v; 0 is 1
	starting   bool  // the phone's machine does not run yet: its state after phone is starting
	// answer is a call's result: data (a JSON object), a picture, or an error; nil gives {"tool": <tool>}.
	answer func(c callMsg) (string, []byte, *wireErr)
	// applyDelay holds the agent's answer this long before it is applied (a starved page).
	applyDelay time.Duration
	// fileGate, while open, holds the file channel's reading (a slow link).
	fileGate chan struct{}

	mu        sync.Mutex
	sock      *websocket.Conn
	token     string
	commit    string
	agentFp   string
	who       string
	words     [2]string
	accepted  map[string]bool
	approved  bool // this seat
	approves  int
	pc        *webrtc.PeerConnection
	olds      []*webrtc.PeerConnection // peers a new offer left up
	offer     string
	held      *webrtc.SessionDescription
	local     []webrtc.ICECandidateInit
	ch        map[string]*webrtc.DataChannel
	open      int
	ticks     int
	ctlGot    []string
	calls     []callMsg
	heads     []fileHead
	fileBytes []byte
	netIn     chan []byte
	events    chan string
	closing   bool
}

func newTestPage(t *testing.T, rm *testRoom, secret string) *testPage {
	t.Helper()
	return newTestPageTuned(t, rm, secret, nil)
}

func newTestPageTuned(t *testing.T, rm *testRoom, secret string, tune func(*webrtc.SettingEngine)) *testPage {
	t.Helper()
	return newTestPageWith(t, rm, secret, tune, nil)
}

// newTestPageWith runs init on the page before it opens the room.
func newTestPageWith(t *testing.T, rm *testRoom, secret string, tune func(*webrtc.SettingEngine), init func(*testPage)) *testPage {
	t.Helper()
	k, err := deriveKeys(secret, linkNames)
	if err != nil {
		t.Fatal(err)
	}
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	cert, err := webrtc.GenerateCertificate(key)
	if err != nil {
		t.Fatal(err)
	}
	fps, _ := cert.GetFingerprints()
	var se webrtc.SettingEngine
	se.LoggerFactory = quietLogs{}
	loopbackPion(&se)
	if tune != nil {
		tune(&se)
	}
	p := &testPage{t: t, rm: rm, k: k, url: "ws" + strings.TrimPrefix(rm.srv.URL, "http") + "/link/" + k.room,
		api: webrtc.NewAPI(webrtc.WithSettingEngine(se)), cert: *cert, fp: normFp(fps[0].Value),
		accepted: map[string]bool{}, ch: map[string]*webrtc.DataChannel{}, netIn: make(chan []byte, 1024), events: make(chan string, 1024)}
	t.Cleanup(p.close)
	if init != nil {
		init(p)
	}
	p.dial(false)
	p.await("open")
	return p
}

func (p *testPage) event(e string) {
	select {
	case p.events <- e:
	default:
	}
}

// drain drops the events seen so far, so that the next await waits for a new one.
func (p *testPage) drain() {
	for {
		select {
		case <-p.events:
		default:
			return
		}
	}
}

// await waits for an event, dropping the others before it.
func (p *testPage) await(want string) {
	p.t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case e := <-p.events:
			if e == want {
				return
			}
		case <-deadline:
			p.t.Fatalf("the page saw no %q in 10 s", want)
		}
	}
}

func (p *testPage) close() {
	p.mu.Lock()
	p.closing = true
	pc, sock, olds := p.pc, p.sock, p.olds
	p.mu.Unlock()
	for _, o := range olds {
		o.Close()
	}
	if pc != nil {
		pc.Close()
	}
	if sock != nil {
		sock.CloseNow()
	}
}

// dial opens the room as its page, or comes back to its seat; a room lost meanwhile is opened again.
func (p *testPage) dial(back bool) {
	url := p.url + "?side=page"
	p.mu.Lock()
	if back {
		url += "&back=1&token=" + p.token
	}
	p.mu.Unlock()
	c, _, err := websocket.Dial(context.Background(), url, &websocket.DialOptions{HTTPHeader: map[string][]string{"Origin": {p.rm.srv.URL}}})
	if err != nil {
		p.t.Errorf("the page's room: %v", err)
		return
	}
	p.mu.Lock()
	p.sock = c
	p.mu.Unlock()
	go p.read(c, back)
}

func (p *testPage) read(c *websocket.Conn, back bool) {
	heard := false
	for {
		_, b, err := c.Read(context.Background())
		if err != nil {
			p.mu.Lock()
			mine := c == p.sock && !p.closing
			p.mu.Unlock()
			if !mine {
				return
			}
			p.event("page room closed")
			time.Sleep(20 * time.Millisecond)
			// Back to the seat; a room that is gone (a deploy) is opened again under the same id.
			p.dial(heard || !back)
			return
		}
		heard = true
		var m map[string]any
		json.Unmarshal(b, &m)
		p.onRoom(m)
	}
}

func (p *testPage) say(m map[string]any) {
	p.mu.Lock()
	c := p.sock
	p.mu.Unlock()
	b, _ := json.Marshal(m)
	if c != nil {
		c.Write(context.Background(), websocket.MessageText, b)
	}
}

func (p *testPage) onRoom(m map[string]any) {
	t, _ := m["t"].(string)
	p.event("room " + t)
	switch t {
	case "open":
		p.mu.Lock()
		p.token, _ = m["token"].(string)
		p.mu.Unlock()
		p.event("open")
	case "joined":
		p.mu.Lock()
		p.approved, p.commit = false, ""
		p.mu.Unlock()
	case "commit":
		p.mu.Lock()
		p.commit, _ = m["c"].(string)
		p.mu.Unlock()
		p.say(map[string]any{"t": "hello", "fp": p.fp, "mac": p.k.fpMac("send", p.fp)})
	case "hello":
		fp, _ := m["fp"].(string)
		mac, _ := m["mac"].(string)
		who, _ := m["who"].(string)
		p.mu.Lock()
		if p.commit != p.k.commitOf(fp) || !p.k.verify("get\n"+fp+"\n"+who, mac) {
			p.mu.Unlock()
			p.t.Errorf("the agent's hello does not check")
			p.say(map[string]any{"t": "cancel", "why": "unverified"})
			return
		}
		if p.open >= 3 && p.agentFp != "" && fp != p.agentFp {
			// The page holds another AI: this joiner is refused busy, and only its seat is freed.
			p.mu.Unlock()
			p.event("busy")
			p.say(map[string]any{"t": "refuse", "why": "busy"})
			return
		}
		p.agentFp, p.who, p.words = fp, who, p.k.checkWords(p.fp, fp)
		again := p.accepted[fp]
		fresh := p.open < 3
		p.mu.Unlock()
		p.event("words")
		if fresh {
			p.makeOffer()
		}
		if again {
			// The fingerprint accepted in this link's life comes back with no card.
			p.say(map[string]any{"t": "approve"})
			p.mu.Lock()
			p.approved = true
			p.mu.Unlock()
		} else if p.autoAccept && (p.vouched == "" || p.vouched == fp) {
			p.Accept()
		}
	case "sdp":
		sdp, _ := m["sdp"].(string)
		mac, _ := m["mac"].(string)
		p.mu.Lock()
		ok := p.k.verify(sdpText("answer", sdp, p.offer), mac) && sdpFingerprint(sdp) == p.agentFp && sdpRefusal(sdp) == ""
		p.mu.Unlock()
		if !ok {
			p.t.Errorf("the agent's answer does not check")
			return
		}
		p.event("answer")
		p.mu.Lock()
		p.held = &webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: sdp}
		apply := p.approved
		p.mu.Unlock()
		if apply {
			p.apply()
		}
	case "bye":
		// The agent left: its peer is done, and the next joiner gets a new offer.
		p.mu.Lock()
		pc := p.pc
		p.pc, p.open = nil, 0
		p.mu.Unlock()
		if pc != nil {
			pc.Close()
		}
		// The page acts on either copy of a bye: a peer that closes can drop the one on ctl.
		why, _ := m["why"].(string)
		p.event("bye " + why)
	case "cand":
		c, ok := candOf(mustJSON(m["c"]))
		p.mu.Lock()
		pc := p.pc
		p.mu.Unlock()
		if ok && pc != nil {
			pc.AddICECandidate(c)
		}
	}
}

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

// Accept is the person's Accept: approve, the held answer applied, the candidates both ways.
func (p *testPage) Accept() {
	p.say(map[string]any{"t": "approve"})
	p.mu.Lock()
	p.approved = true
	p.approves++
	p.accepted[p.agentFp] = true
	p.mu.Unlock()
	p.apply()
}

func (p *testPage) Refuse() { p.say(map[string]any{"t": "refuse", "why": "not now"}) }

func (p *testPage) apply() {
	p.mu.Lock()
	held, pc, delay := p.held, p.pc, p.applyDelay
	p.held = nil
	local := p.local
	p.local = nil
	p.mu.Unlock()
	if held != nil {
		time.Sleep(delay)
	}
	if held != nil && pc != nil && !p.noApply {
		if err := pc.SetRemoteDescription(*held); err != nil {
			// A bye, a new offer or the test's end may close this peer first: only the current peer's error counts.
			p.mu.Lock()
			current := p.pc == pc && !p.closing
			p.mu.Unlock()
			if current {
				p.t.Errorf("the answer: %v", err)
			}
		}
	}
	for _, c := range local {
		p.say(map[string]any{"t": "cand", "c": c})
	}
}

// makeOffer makes a new peer (the same certificate) with the three channels and offers it through the room.
func (p *testPage) makeOffer() { p.newOffer(true) }

// reoffer is a drop that the program has not seen yet: the new offer goes while the old peer is still up.
func (p *testPage) reoffer() { p.newOffer(false) }

func (p *testPage) newOffer(closeOld bool) {
	pc, err := p.api.NewPeerConnection(webrtc.Configuration{Certificates: []webrtc.Certificate{p.cert}})
	if err != nil {
		p.t.Fatal(err)
	}
	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		j := c.ToJSON()
		p.mu.Lock()
		if p.pc != pc {
			p.mu.Unlock()
			return
		}
		if !p.approved {
			p.local = append(p.local, j)
			p.mu.Unlock()
			return
		}
		p.mu.Unlock()
		p.say(map[string]any{"t": "cand", "c": j})
	})
	chans := map[string]*webrtc.DataChannel{}
	for _, label := range []string{"ctl", "net", "file"} {
		dc, err := pc.CreateDataChannel(label, nil)
		if err != nil {
			p.t.Fatal(err)
		}
		chans[label] = dc
		dc.OnOpen(func() {
			p.mu.Lock()
			if p.pc == pc {
				p.open++
			}
			p.mu.Unlock()
			p.event("open " + label)
		})
		dc.OnClose(func() { p.event("closed " + label) })
	}
	chans["ctl"].OnMessage(func(m webrtc.DataChannelMessage) { p.onCtl(pc, m) })
	chans["net"].OnMessage(func(m webrtc.DataChannelMessage) { p.netIn <- m.Data })
	chans["file"].OnMessage(func(m webrtc.DataChannelMessage) {
		p.mu.Lock()
		gate := p.fileGate
		p.mu.Unlock()
		if gate != nil {
			<-gate
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		if m.IsString {
			h, err := decodeFileHead(m.Data)
			if err != nil {
				p.t.Errorf("a file head %v", err)
			}
			p.heads = append(p.heads, h)
			return
		}
		p.fileBytes = append(p.fileBytes, m.Data...)
	})
	offer, err := pc.CreateOffer(nil)
	if err == nil {
		err = pc.SetLocalDescription(offer)
	}
	if err != nil {
		p.t.Fatal(err)
	}
	o2 := sdpWithoutAddresses(offer.SDP)
	p.mu.Lock()
	old := p.pc
	p.pc, p.offer, p.ch, p.open, p.local, p.held = pc, o2, chans, 0, nil, nil
	if old != nil && !closeOld {
		p.olds = append(p.olds, old)
		old = nil
	}
	p.mu.Unlock()
	if old != nil {
		old.Close()
	}
	p.say(map[string]any{"t": "sdp", "kind": "offer", "sdp": o2, "mac": p.k.sdpMac("offer", o2, "")})
}

// drop is a dropped connection: the page closes its peer and offers a new one with the same certificate.
func (p *testPage) drop() {
	p.mu.Lock()
	pc := p.pc
	p.pc = nil
	p.mu.Unlock()
	pc.Close()
	p.makeOffer()
}

// ran is the phone's machine running: state ready.
func (p *testPage) ran() {
	p.mu.Lock()
	p.starting = false
	p.mu.Unlock()
	p.ctlSend(stateMsg{T: "state", State: "ready"})
}

// endLink ends the link with bye why on ctl and in the room, and the link stays off (no new room).
func (p *testPage) endLink(why string) {
	p.mu.Lock()
	p.closing = true
	p.mu.Unlock()
	p.ctlSend(byeMsg{"bye", why})
	p.say(map[string]any{"t": "bye", "why": why})
}

// stopLink is the person's Stop: bye stop on ctl and in the room, and the link stays off (no new room).
func (p *testPage) stopLink() {
	p.mu.Lock()
	p.closing = true
	p.mu.Unlock()
	p.ctlSend(byeMsg{"bye", "stop"})
	p.say(map[string]any{"t": "bye", "why": "stop"})
}

func (p *testPage) ctlSend(m any) {
	p.mu.Lock()
	c := p.ch["ctl"]
	p.mu.Unlock()
	c.SendText(string(encodeWire(m)))
}

func (p *testPage) onCtl(pc *webrtc.PeerConnection, msg webrtc.DataChannelMessage) {
	m, err := decodeFromProgram(msg.Data)
	if err != nil {
		p.t.Errorf("the program sent %q: %v", msg.Data, err)
		return
	}
	p.mu.Lock()
	switch m := m.(type) {
	case bareMsg:
		if m.T == "tick" {
			p.ticks++
		} else {
			p.ctlGot = append(p.ctlGot, m.T)
		}
	case byeMsg:
		p.ctlGot = append(p.ctlGot, "bye "+m.Why)
	default:
		b, _ := json.Marshal(m)
		var t struct{ T string }
		json.Unmarshal(b, &t)
		p.ctlGot = append(p.ctlGot, t.T)
	}
	p.mu.Unlock()
	switch m := m.(type) {
	case helloMsg:
		v := p.phoneV
		if v == 0 {
			v = 1
		}
		name := p.name
		if name == "" {
			name = "shopping"
		}
		p.ctlSend(phoneMsg{"phone", v, name, "17", false, screenSize{1080, 1920, 480}, p.opened})
		// As the page, its state right after the phone.
		p.mu.Lock()
		st := "ready"
		if p.starting {
			st = "starting"
		}
		p.mu.Unlock()
		p.ctlSend(stateMsg{T: "state", State: st})
		p.event("phone")
	case callMsg:
		p.mu.Lock()
		p.calls = append(p.calls, m)
		p.mu.Unlock()
		p.event("call " + m.Tool)
		go p.run(m)
	case cancelMsg:
		p.event(fmt.Sprintf("cancel %d", m.Call))
	case closeMsg:
		p.event(fmt.Sprintf("close %v", m.Save))
		if p.onClose != nil {
			go p.onClose(p, m.Save)
		}
	case numMsg:
		if m.T == "ping" {
			p.ctlSend(numMsg{"pong", m.N})
		}
	case byeMsg:
		p.event("bye " + m.Why)
	case bareMsg:
		p.event(m.T)
	}
}

func (p *testPage) run(c callMsg) {
	data, image, werr := `{"tool":"`+c.Tool+`"}`, []byte(nil), (*wireErr)(nil)
	p.mu.Lock()
	answer := p.answer
	p.mu.Unlock()
	if answer != nil {
		data, image, werr = answer(c)
	}
	if werr != nil {
		p.ctlSend(resultMsg{T: "result", Call: c.Call, OK: false, Error: werr})
		return
	}
	r := resultMsg{T: "result", Call: c.Call, OK: true, Data: json.RawMessage(data)}
	if image != nil {
		r.Image = &imageHead{"image/png", int64(len(image))}
	}
	p.ctlSend(r)
	p.mu.Lock()
	ctl := p.ch["ctl"]
	p.mu.Unlock()
	for len(image) > 0 {
		n := min(len(image), partMax)
		ctl.Send(image[:n])
		image = image[n:]
	}
}

func (p *testPage) setAnswer(f func(c callMsg) (string, []byte, *wireErr)) {
	p.mu.Lock()
	p.answer = f
	p.mu.Unlock()
}

func (p *testPage) got() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.ctlGot)
}

// connectReady is connect_phone until ready: waiting with the words, then ready after the page's Accept.
func connectReady(t *testing.T, l *Link, p *testPage) (json.RawMessage, Phone) {
	t.Helper()
	link := linkOf(p.rm, testSecret)
	data, ph, err := l.Connect(context.Background(), link, "Test Agent", 10*time.Second, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if ph == nil {
		if !p.autoAccept {
			p.await("words")
			p.Accept()
		}
		data, ph, err = l.Connect(context.Background(), link, "Test Agent", 10*time.Second, nil)
		if err != nil || ph == nil {
			t.Fatalf("connect again: %s %v", data, err)
		}
	}
	return data, ph
}

func call(t *testing.T, ph Phone, tool string) (json.RawMessage, *AgentErr) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	data, _, err := ph.Call(ctx, tool, json.RawMessage(`{}`), nil)
	return data, err
}

func count(list []string, s string) int {
	n := 0
	for _, x := range list {
		if x == s {
			n++
		}
	}
	return n
}

func within(t *testing.T, d time.Duration, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(d); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("%s: not within %v", what, d)
		}
	}
}

// The words come before approved, no candidate goes before it, and ready brings the phone's facts after the Accept.
func TestLinkWaitingThenReady(t *testing.T) {
	for _, binary := range []bool{false, true} {
		t.Run(fmt.Sprintf("binary=%v", binary), func(t *testing.T) {
			rm := newTestRoom(t)
			rm.binary = binary
			pg := newTestPage(t, rm, testSecret)
			l := testLink(rm)
			var progress []string
			data, ph, err := l.Connect(context.Background(), linkOf(rm, testSecret), "Test Agent 🤖", 10*time.Second, func(s string) { progress = append(progress, s) })
			if err != nil || ph != nil {
				t.Fatalf("first answer %s %v %v", data, ph, err)
			}
			pg.await("words")
			pg.mu.Lock()
			words, who := pg.words, pg.who
			pg.mu.Unlock()
			if string(data) != fmt.Sprintf(`{"state":"waiting","words":["%s","%s"]}`, words[0], words[1]) || who != "Test Agent 🤖" {
				t.Fatalf("waiting %s, the page's words %v, who %q", data, words, who)
			}
			pg.await("answer")
			time.Sleep(200 * time.Millisecond)
			if said := rm.saidBy("agent"); slices.Contains(said, "cand") || len(said) < 3 || !slices.Equal(said[:3], []string{"commit", "hello", "sdp"}) {
				t.Fatalf("before approved the agent said %q", said)
			}
			go func() {
				time.Sleep(100 * time.Millisecond)
				pg.Accept()
			}()
			data, ph, err = l.Connect(context.Background(), linkOf(rm, testSecret), "ignored", 10*time.Second, nil)
			if err != nil || ph == nil {
				t.Fatalf("ready %s %v", data, err)
			}
			jsonEqual(t, "ready", data, fmt.Sprintf(`{"state":"ready","words":["%s","%s"],"name":"shopping","android":"17","lite":false,"screen":"1080p"}`, words[0], words[1]))
			if r := ph.Row(); r != (PhoneRow{Name: "shopping", Android: "17", Screen: "1080p", State: "ready", Via: "link", CPUs: 4}) {
				t.Errorf("row %+v", r)
			}
			said := rm.saidBy("agent")
			if i := slices.Index(said, "cand"); i < 0 {
				t.Errorf("no candidate after approved: %q", said)
			}
			if got := pg.got(); !slices.Equal(got[:1], []string{"hello"}) {
				t.Errorf("ctl %q", got)
			}
			if d, err := call(t, ph, "snapshot"); err != nil || string(d) != `{"tool":"snapshot"}` {
				t.Errorf("a call: %s %v", d, err)
			}
			// The same link answers its phone at once.
			if _, again, err := l.Connect(context.Background(), linkOf(rm, testSecret), "x", 0, nil); again != ph || err != nil {
				t.Errorf("again %v %v", again, err)
			}
			if rm.agentConnects() != 1 {
				t.Errorf("%d joins", rm.agentConnects())
			}
		})
	}
}

// connect_phone again with the same link waits on the same request: one join, the same words.
func TestLinkCalledAgainWaitsOnTheSameRequest(t *testing.T) {
	rm := newTestRoom(t)
	pg := newTestPage(t, rm, testSecret)
	l := testLink(rm)
	first, _, err := l.Connect(context.Background(), linkOf(rm, testSecret), "a", 10*time.Second, nil)
	if err != nil {
		t.Fatal(err)
	}
	type got struct {
		data json.RawMessage
		ph   Phone
		err  *AgentErr
	}
	answers := make(chan got, 2)
	for range 2 {
		go func() {
			d, ph, err := l.Connect(context.Background(), linkOf(rm, testSecret), "b", 10*time.Second, nil)
			answers <- got{d, ph, err}
		}()
	}
	select {
	case a := <-answers:
		t.Fatalf("answered before the Accept: %s", a.data)
	case <-time.After(300 * time.Millisecond):
	}
	// Within its wait it answers waiting with the same words.
	d, ph, err := l.Connect(context.Background(), linkOf(rm, testSecret), "c", 100*time.Millisecond, nil)
	if err != nil || ph != nil || string(d) != string(first) {
		t.Errorf("short wait %s %v", d, err)
	}
	pg.Accept()
	for range 2 {
		a := <-answers
		if a.err != nil || a.ph == nil {
			t.Fatalf("%s %v", a.data, a.err)
		}
	}
	if rm.agentConnects() != 1 {
		t.Errorf("%d joins", rm.agentConnects())
	}
	pg.mu.Lock()
	defer pg.mu.Unlock()
	if pg.who != "a" {
		t.Errorf("who %q", pg.who)
	}
}

// The person's Refuse, and the card that ran out: refused; the next connect_phone asks again.
func TestLinkRefusedAndExpired(t *testing.T) {
	rm := newTestRoom(t)
	pg := newTestPage(t, rm, testSecret)
	l := testLink(rm)
	link := linkOf(rm, testSecret)
	if _, _, err := l.Connect(context.Background(), link, "a", 10*time.Second, nil); err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(100 * time.Millisecond)
		pg.Refuse()
	}()
	if _, ph, err := l.Connect(context.Background(), link, "a", 10*time.Second, nil); ph != nil || err == nil || err.Code != "refused" {
		t.Fatalf("refuse: %v", err)
	}
	// A new request: a new card that runs out.
	if _, _, err := l.Connect(context.Background(), link, "a", 10*time.Second, nil); err != nil {
		t.Fatal(err)
	}
	if rm.agentConnects() != 2 {
		t.Errorf("%d joins", rm.agentConnects())
	}
	go func() {
		time.Sleep(100 * time.Millisecond)
		rm.expireAgent(pg.k.room)
	}()
	if _, _, err := l.Connect(context.Background(), link, "a", 10*time.Second, nil); err == nil || err.Code != "refused" {
		t.Fatalf("expired: %v", err)
	}
}

// After ready the room's refuse is its drop: the program joins again, the page approves at once, calls go on.
func TestLinkRefuseAfterReadyIsARoomDrop(t *testing.T) {
	rm := newTestRoom(t)
	pg := newTestPage(t, rm, testSecret)
	l := testLink(rm)
	_, ph := connectReady(t, l, pg)
	rm.expireAgent(pg.k.room)
	within(t, 5*time.Second, "a new join", func() bool { return rm.agentConnects() == 2 })
	within(t, 5*time.Second, "the new seat approved", func() bool { return count(rm.saidBy("page"), "approve") == 2 })
	if d, err := call(t, ph, "snapshot"); err != nil {
		t.Fatalf("after the drop: %s %v", d, err)
	}
	if ph.Row().State != "ready" || pg.approves != 1 {
		t.Errorf("row %+v, %d Accepts", ph.Row(), pg.approves)
	}
}

// No channel within noPath of the Accept: no_path.
func TestLinkNoPath(t *testing.T) {
	rm := newTestRoom(t)
	pg := newTestPage(t, rm, testSecret)
	pg.noApply = true
	l := testLink(rm)
	link := linkOf(rm, testSecret)
	if _, _, err := l.Connect(context.Background(), link, "a", 10*time.Second, nil); err != nil {
		t.Fatal(err)
	}
	pg.await("answer")
	pg.Accept()
	start := time.Now()
	_, ph, err := l.Connect(context.Background(), link, "a", 10*time.Second, nil)
	if ph != nil || err == nil || err.Code != "no_path" {
		t.Fatalf("%v", err)
	}
	if d := time.Since(start); d < 800*time.Millisecond || d > 3*time.Second {
		t.Errorf("after %v", d)
	}
	within(t, time.Second, "the room told", func() bool { return slices.Contains(rm.saidBy("agent"), "cancel") })
}

// A second program on the same link is busy (the seat is taken, or too many joins); the first one's calls go on.
func TestLinkSecondProgramIsBusy(t *testing.T) {
	rm := newTestRoom(t)
	pg := newTestPage(t, rm, testSecret)
	pg.autoAccept = true
	first := testLink(rm)
	_, ph := connectReady(t, first, pg)
	second := testLink(rm)
	if _, _, err := second.Connect(context.Background(), linkOf(rm, testSecret), "b", 5*time.Second, nil); err == nil || err.Code != "phone_busy" {
		t.Fatalf("taken: %v", err)
	}
	if d, err := call(t, ph, "snapshot"); err != nil {
		t.Fatalf("the first program's call: %s %v", d, err)
	}
	// Six joins a minute per room: the seventh is closed 4429.
	other := newTestPage(t, rm, "b3RoZXIgdGVzdCBzZWNyZQ")
	for i := range 7 {
		l := testLink(rm)
		_, _, err := l.Connect(context.Background(), linkOf(rm, "b3RoZXIgdGVzdCBzZWNyZQ"), "c", 5*time.Second, nil)
		if i < 6 && err != nil {
			t.Fatalf("join %d: %v", i, err)
		}
		if i == 6 && (err == nil || err.Code != "phone_busy") {
			t.Fatalf("the seventh join: %v", err)
		}
		if i < 6 {
			l.Bye(context.Background())
			within(t, 5*time.Second, "the seat free", func() bool {
				rm.mu.Lock()
				defer rm.mu.Unlock()
				return rm.links[other.k.room].agent == nil
			})
		}
	}
	if d, err := call(t, ph, "snapshot"); err != nil {
		t.Fatalf("the first program's call after: %s %v", d, err)
	}
}

// A second program joins a held link while the first one's room seat is free: the page says hello, then refuses it
// busy. It gets phone_busy, never waiting, and no progress message holds a check word.
func TestLinkSecondProgramOnAHeldLink(t *testing.T) {
	rm := newTestRoom(t)
	rm.seat = 100 * time.Millisecond
	pg := newTestPage(t, rm, testSecret)
	pg.autoAccept = true
	first := testLink(rm)
	// The first program reaches the room once: after its socket drops, its seat is freed while its channels hold.
	var dials atomic.Int32
	first.Dial = func(ctx context.Context, url string) (*websocket.Conn, error) {
		if dials.Add(1) > 1 {
			return nil, fmt.Errorf("the room is out of reach")
		}
		return dialRoom(ctx, url)
	}
	_, ph := connectReady(t, first, pg)
	rm.dropAgent(pg.k.room)
	within(t, 5*time.Second, "the first program's seat free", func() bool {
		rm.mu.Lock()
		defer rm.mu.Unlock()
		lk := rm.links[pg.k.room]
		return lk != nil && lk.agent == nil
	})
	second := testLink(rm)
	var mu sync.Mutex
	var progress []string
	data, ph2, err := second.Connect(context.Background(), linkOf(rm, testSecret), "b", 5*time.Second, func(s string) {
		mu.Lock()
		progress = append(progress, s)
		mu.Unlock()
	})
	if ph2 != nil || code(err) != "phone_busy" {
		t.Fatalf("the second program: %s %v", data, err)
	}
	words := pg.k.checkWords(pg.fp, second.kit.fp)
	mu.Lock()
	defer mu.Unlock()
	for _, p := range progress {
		if strings.Contains(p, words[0]) || strings.Contains(p, words[1]) {
			t.Errorf("a progress message with a word: %q", p)
		}
	}
	if d, err := call(t, ph, "snapshot"); err != nil {
		t.Errorf("the first program's call: %s %v", d, err)
	}
}

// The room goes (a deploy): calls go on over the channels, and the program joins the room again.
func TestLinkSurvivesTheRoomGoing(t *testing.T) {
	rm := newTestRoom(t)
	pg := newTestPage(t, rm, testSecret)
	pg.autoAccept = true
	l := testLink(rm)
	_, ph := connectReady(t, l, pg)
	rm.deploy()
	for range 3 {
		if d, err := call(t, ph, "snapshot"); err != nil {
			t.Fatalf("while the room is gone: %s %v", d, err)
		}
	}
	within(t, 5*time.Second, "joined again", func() bool { return rm.agentConnects() >= 2 })
	within(t, 5*time.Second, "approved again with no card", func() bool {
		rm.mu.Lock()
		defer rm.mu.Unlock()
		lk := rm.links[pg.k.room]
		return lk != nil && lk.phase == "approved"
	})
	if pg.approves != 1 || ph.Row().State != "ready" {
		t.Errorf("%d Accepts, row %+v", pg.approves, ph.Row())
	}
	// A dropped agent socket comes back to its seat.
	before := rm.agentConnects()
	rm.dropAgent(pg.k.room)
	within(t, 5*time.Second, "back", func() bool { return rm.agentConnects() > before && slices.Contains(rm.saidBy("agent"), "commit") })
	if d, err := call(t, ph, "snapshot"); err != nil {
		t.Fatalf("after: %s %v", d, err)
	}
}

// A dropped connection: the page's new offer gets an answer with the same certificate, ready again with no new
// approve; a call in flight when the link drops for good answers link_lost after lost.
func TestLinkDropAndNewOffer(t *testing.T) {
	for _, slow := range []bool{false, true} {
		t.Run(fmt.Sprintf("slow=%v", slow), func(t *testing.T) { linkDropAndNewOffer(t, slow) })
	}
}

func linkDropAndNewOffer(t *testing.T, slow bool) {
	rm := newTestRoom(t)
	pg := newTestPage(t, rm, testSecret)
	pg.autoAccept = true
	l := testLink(rm)
	_, ph := connectReady(t, l, pg)
	fp := pg.agentFp
	if slow {
		pg.mu.Lock()
		pg.applyDelay = 1100 * time.Millisecond
		pg.mu.Unlock()
	}
	// The first peer's events are old: the waits below are for the new peer's.
	pg.drain()
	pg.drop()
	pg.await("phone")
	within(t, 10*time.Second, "ready on the new peer", func() bool { return ph.Row().State == "ready" && livePhone(ph) })
	if d, err := call(t, ph, "snapshot"); err != nil {
		t.Fatalf("after the new offer: %s %v", d, err)
	}
	if pg.agentFp != fp || pg.approves != 1 || count(rm.saidBy("page"), "approve") != 1 {
		t.Errorf("the fingerprint changed, or approved again: %d", pg.approves)
	}
	// A call in flight; the page goes and never offers again.
	hold := make(chan struct{})
	pg.setAnswer(func(c callMsg) (string, []byte, *wireErr) {
		<-hold
		return `{}`, nil, nil
	})
	defer close(hold)
	pg.drain()
	done := make(chan *AgentErr, 1)
	go func() {
		_, err := call(t, ph, "snapshot")
		done <- err
	}()
	pg.await("call snapshot")
	pg.mu.Lock()
	pc := pg.pc
	pg.pc = nil
	pg.mu.Unlock()
	start := time.Now()
	pc.Close()
	within(t, 3*time.Second, "reconnecting", func() bool { return ph.Row().State == "reconnecting" })
	err := <-done
	if err == nil || err.Code != "link_lost" {
		t.Fatalf("%v", err)
	}
	if d := time.Since(start); d < 800*time.Millisecond || d > 3*time.Second {
		t.Errorf("link_lost after %v", d)
	}
	// After letGo the phone is let go and its link ends.
	within(t, 5*time.Second, "let go", func() bool {
		_, _, err := ph.Call(context.Background(), "snapshot", nil, nil)
		return err != nil && err.Code == "link_lost"
	})
}

// The page's new offer comes before the program saw its peer drop: a call sent on the old peer, which the page never
// answers, answers link_lost after lost instead of holding the phone until its 55 s.
func TestLinkNewOfferLosesTheOldPeersCalls(t *testing.T) {
	rm := newTestRoom(t)
	pg := newTestPage(t, rm, testSecret)
	pg.autoAccept = true
	l := testLink(rm)
	_, ph := connectReady(t, l, pg)
	hold := make(chan struct{})
	defer close(hold)
	pg.setAnswer(func(c callMsg) (string, []byte, *wireErr) {
		<-hold
		return `{}`, nil, nil
	})
	pg.drain()
	done := make(chan *AgentErr, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_, _, err := ph.Call(ctx, "snapshot", nil, nil)
		done <- err
	}()
	pg.await("call snapshot")
	start := time.Now()
	pg.reoffer()
	pg.await("phone")
	select {
	case err := <-done:
		if code(err) != "link_lost" {
			t.Fatalf("%v", err)
		}
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("link_lost after %v", d)
		}
	case <-time.After(8 * time.Second):
		t.Fatal("the call on the old peer had no answer in 8 s")
	}
	// The new peer takes calls.
	pg.setAnswer(nil)
	if d, err := call(t, ph, "snapshot"); err != nil {
		t.Errorf("a call on the new peer: %s %v", d, err)
	}
}

// livePhone: the program's loop has the page's phone on the current channels, so a call goes out at once.
func livePhone(ph Phone) bool {
	r := ph.(*linkedPhone).r
	live := make(chan bool, 1)
	if !r.do(func() { live <- r.live }) {
		return false
	}
	return <-live
}

// A page newer than the program: program_old, and the program says bye old.
func TestLinkProgramOld(t *testing.T) {
	rm := newTestRoom(t)
	pg := newTestPage(t, rm, testSecret)
	pg.autoAccept = true
	pg.phoneV = 2
	l := testLink(rm)
	link := linkOf(rm, testSecret)
	if _, _, err := l.Connect(context.Background(), link, "a", 10*time.Second, nil); err != nil {
		t.Fatal(err)
	}
	if _, ph, err := l.Connect(context.Background(), link, "a", 10*time.Second, nil); ph != nil || err == nil || err.Code != "program_old" {
		t.Fatalf("%v", err)
	}
	pg.await("bye old")
}

// tick every tickEvery while a call is in flight, and none at other times.
func TestLinkTicksOnlyDuringACall(t *testing.T) {
	rm := newTestRoom(t)
	pg := newTestPage(t, rm, testSecret)
	pg.autoAccept = true
	l := testLink(rm)
	_, ph := connectReady(t, l, pg)
	ticks := func() int {
		pg.mu.Lock()
		defer pg.mu.Unlock()
		return pg.ticks
	}
	time.Sleep(300 * time.Millisecond)
	if n := ticks(); n != 0 {
		t.Fatalf("%d ticks before a call", n)
	}
	pg.setAnswer(func(c callMsg) (string, []byte, *wireErr) {
		time.Sleep(500 * time.Millisecond)
		return `{}`, nil, nil
	})
	if _, err := call(t, ph, "wait_for"); err != nil {
		t.Fatal(err)
	}
	n := ticks()
	if n < 5 || n > 12 {
		t.Errorf("%d ticks in a call of 500 ms", n)
	}
	time.Sleep(300 * time.Millisecond)
	if ticks() != n {
		t.Errorf("ticks after the call: %d, then %d", n, ticks())
	}
}

// The end of stdin: bye on every link, on ctl and in the room.
func TestLinkByeAtTheEndOfStdin(t *testing.T) {
	rm := newTestRoom(t)
	pg := newTestPage(t, rm, testSecret)
	pg.autoAccept = true
	waiting := newTestPage(t, rm, "b3RoZXIgdGVzdCBzZWNyZQ")
	l := testLink(rm)
	s := &Server{Phones: &Phones{}, Link: l}
	l.drop = s.Phones.Drop
	c := newClient(t, s)
	c.initialize("2025-06-18", "Test Agent")
	link := linkOf(rm, testSecret)
	c.tool(1, "connect_phone", map[string]any{"link": link})
	r := c.tool(2, "connect_phone", map[string]any{"link": link})
	if sc := r["structuredContent"].(map[string]any); sc["state"] != "ready" || sc["phone"] != "shopping@17" {
		t.Fatalf("%v", r)
	}
	c.tool(3, "connect_phone", map[string]any{"link": linkOf(rm, "b3RoZXIgdGVzdCBzZWNyZQ")})
	c.end()
	pg.await("bye left")
	within(t, 3*time.Second, "both rooms told", func() bool {
		return count(rm.saidBy("agent"), "bye") == 2
	})
	_ = waiting
	if len(s.Phones.Rows()) != 0 {
		t.Errorf("rows %v", s.Phones.Rows())
	}
}

// After the person's Stop the phone's handle answers link_ended with Stop's text until the AI connects again, and the
// next connect_phone joins the room at once instead of repeating the end.
func TestLinkStopAnswersItsEndUntilConnectedAgain(t *testing.T) {
	rm := newTestRoom(t)
	pg := newTestPage(t, rm, testSecret)
	pg.autoAccept = true
	l := testLink(rm)
	s := &Server{Phones: &Phones{}, Link: l}
	l.drop = s.Phones.Drop
	c := newClient(t, s)
	c.initialize("2025-06-18", "Test Agent")
	link := linkOf(rm, testSecret)
	c.tool(1, "connect_phone", map[string]any{"link": link})
	if sc := c.tool(2, "connect_phone", map[string]any{"link": link})["structuredContent"].(map[string]any); sc["phone"] != "shopping@17" {
		t.Fatalf("%v", sc)
	}
	pg.stopLink()
	id := 3
	within(t, 5*time.Second, "the link ended", func() bool {
		id++
		return asJSON(c.tool(id, "list_phones", nil)["structuredContent"].(map[string]any)["phones"]) == "[]"
	})
	for range 2 {
		id++
		r := c.tool(id, "snapshot", map[string]any{"phone": "shopping@17"})
		if r["isError"] != true || !strings.HasPrefix(text(r, 0), "link_ended: the person pressed Stop") {
			t.Errorf("a call after Stop: %v", r)
		}
	}
	// The next connect_phone joins (the link is off, so the room is gone): no second answer of the old end.
	id++
	r := c.tool(id, "connect_phone", map[string]any{"link": link})
	if r["isError"] != true || !strings.HasPrefix(text(r, 0), "link_ended: the phone's link is not on") || rm.agentConnects() != 2 {
		t.Errorf("connect after Stop: %v, %d joins", r, rm.agentConnects())
	}
	// The person turns the link on again: the phone of the same name takes the same handle.
	const again = "b3RoZXIgdGVzdCBzZWNyZQ"
	pg2 := newTestPage(t, rm, again)
	pg2.autoAccept = true
	id++
	c.tool(id, "connect_phone", map[string]any{"link": linkOf(rm, again)})
	id++
	if sc := c.tool(id, "connect_phone", map[string]any{"link": linkOf(rm, again)})["structuredContent"].(map[string]any); sc["phone"] != "shopping@17" {
		t.Fatalf("connect again: %v", sc)
	}
	id++
	if r := c.tool(id, "snapshot", map[string]any{"phone": "shopping@17"}); r["isError"] != nil {
		t.Errorf("a call on the new link: %v", r)
	}
}

// close_phone of a linked phone: bye left, the tab kept; a new connect_phone needs a new Accept.
func TestLinkClosePhoneLetsGo(t *testing.T) {
	rm := newTestRoom(t)
	pg := newTestPage(t, rm, testSecret)
	l := testLink(rm)
	_, ph := connectReady(t, l, pg)
	data, err := ph.Close(context.Background(), true)
	if err != nil || string(data) != `{"saved":false,"tab":"kept"}` {
		t.Fatalf("%s %v", data, err)
	}
	pg.await("bye left")
	if _, again, err := l.Connect(context.Background(), linkOf(rm, testSecret), "a", 2*time.Second, nil); again != nil || err != nil {
		t.Errorf("again %v %v", again, err)
	}
	if rm.agentConnects() != 2 {
		t.Errorf("%d joins", rm.agentConnects())
	}
}

// A call's picture: its result, then its parts put together; an error result keeps its code and data.
func TestLinkCallResults(t *testing.T) {
	rm := newTestRoom(t)
	pg := newTestPage(t, rm, testSecret)
	pg.autoAccept = true
	l := testLink(rm)
	_, ph := connectReady(t, l, pg)
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 3*partMax+17)...)
	pg.setAnswer(func(c callMsg) (string, []byte, *wireErr) {
		switch c.Tool {
		case "screenshot":
			return `{"width":1}`, png, nil
		case "tap":
			return "", nil, &wireErr{Code: "not_found", Text: "no node", Data: json.RawMessage(`{"near":[]}`)}
		}
		return `{"args":` + string(c.Args) + `}`, nil, nil
	})
	data, image, err := ph.Call(context.Background(), "screenshot", json.RawMessage(`{"max":1024}`), nil)
	if err != nil || string(data) != `{"width":1}` || string(image) != string(png) {
		t.Fatalf("%s %d %v", data, len(image), err)
	}
	if _, _, err := ph.Call(context.Background(), "tap", json.RawMessage(`{"target":{"ref":"e1"}}`), nil); err == nil || err.Code != "not_found" || string(err.Data) != `{"near":[]}` {
		t.Fatalf("%+v", err)
	}
	if data, _, _ := ph.Call(context.Background(), "type", json.RawMessage(`{"text":"<a&b> 🤖"}`), nil); string(data) != `{"args":{"text":"<a&b> 🤖"}}` {
		t.Errorf("args %s", data)
	}
	// A cancelled call sends cancel.
	pg.setAnswer(func(c callMsg) (string, []byte, *wireErr) {
		time.Sleep(time.Second)
		return `{}`, nil, nil
	})
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, _, err := ph.Call(ctx, "snapshot", nil, nil); err == nil || err.Code != "timeout" {
		t.Errorf("%v", err)
	}
	pg.await("cancel 4")
}

// A channel whose max message size is under 65541 ends the link as broken.
func TestLinkSmallMessagesAreBroken(t *testing.T) {
	rm := newTestRoom(t)
	pg := newTestPageTuned(t, rm, testSecret, func(se *webrtc.SettingEngine) { se.SetSCTPMaxMessageSize(65536) })
	pg.autoAccept = true
	l := testLink(rm)
	link := linkOf(rm, testSecret)
	if _, _, err := l.Connect(context.Background(), link, "a", 10*time.Second, nil); err != nil {
		t.Fatal(err)
	}
	if _, ph, err := l.Connect(context.Background(), link, "a", 10*time.Second, nil); ph != nil || err == nil || err.Code != "link_ended" {
		t.Fatalf("%v", err)
	}
	pg.await("bye broken")
}

// Links that are not this site's, and a room that cannot be reached.
func TestLinkBadAndUnreachable(t *testing.T) {
	rm := newTestRoom(t)
	l := testLink(rm)
	if _, _, err := l.Connect(context.Background(), "https://wasmdroid.dev/ai#ai="+testSecret, "a", time.Second, nil); err == nil || err.Code != "link_bad" {
		t.Errorf("another site: %v", err)
	}
	// No room open: the first join is closed 4404.
	if _, _, err := l.Connect(context.Background(), linkOf(rm, testSecret), "a", 5*time.Second, nil); err == nil || err.Code != "link_ended" {
		t.Errorf("no room: %v", err)
	}
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	dead := "http://" + ln.Addr().String()
	ln.Close()
	l2 := &Link{Origin: dead, tune: loopbackPion, times: fastTimes}
	if _, _, err := l2.Connect(context.Background(), dead+"/ai#ai="+testSecret, "a", 5*time.Second, nil); err == nil || err.Code != "site_unreachable" {
		t.Errorf("no site: %v", err)
	}
}

// A whole connect in the program with its stderr kept: no address, no link secret, no check word and no AI name on
// it; pion writes nothing.
func TestNoAddressOrSecretOnStderr(t *testing.T) {
	rm := newTestRoom(t)
	pg := newTestPage(t, rm, testSecret)
	pg.autoAccept = true
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe)
	cmd.Env = append(os.Environ(), "WASMDROID_RELAY_ARGS=mcp -origin "+rm.srv.URL, "WASMDROID_TEST_PION=loopback", "HOME="+t.TempDir())
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	outPipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr syncBuffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	out := bufio.NewReader(outPipe)
	id := 0
	ask := func(method string, params any) map[string]any {
		t.Helper()
		id++
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
		io.WriteString(in, string(b)+"\n")
		for {
			l, err := out.ReadString('\n')
			if err != nil {
				t.Fatalf("stdout ended: %v", err)
			}
			var m map[string]any
			json.Unmarshal([]byte(l), &m)
			if n, ok := m["id"].(float64); ok && int(n) == id {
				return m
			}
		}
	}
	ask("initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "Quiet Agent", "version": "1"}})
	io.WriteString(in, `{"jsonrpc": "2.0", "method": "notifications/initialized"}`+"\n")
	state := ""
	for try := 0; try < 5 && state != "ready"; try++ {
		m := ask("tools/call", map[string]any{"name": "connect_phone", "arguments": map[string]any{"link": linkOf(rm, testSecret)}})
		sc, _ := m["result"].(map[string]any)["structuredContent"].(map[string]any)
		state, _ = sc["state"].(string)
	}
	if state != "ready" {
		t.Fatalf("connect_phone: %q", state)
	}
	if b, _ := json.Marshal(ask("tools/call", map[string]any{"name": "list_phones", "arguments": map[string]any{}})); !strings.Contains(string(b), `"via":"link"`) {
		t.Errorf("list_phones: %s", b)
	}
	in.Close()
	pg.await("bye left")
	cmd.Wait()
	if code := cmd.ProcessState.ExitCode(); code != 0 {
		t.Errorf("exit status %d", code)
	}
	pg.mu.Lock()
	words := pg.words
	pg.mu.Unlock()
	got := stderr.String()
	for what, s := range map[string]string{"the secret": testSecret, "a check word": words[0], "the other word": words[1], "the AI's name": "Quiet Agent", "the room": rm.srv.URL[len("http://"):]} {
		if s == "" || strings.Contains(got, s) {
			t.Errorf("stderr names %s (or the test lacks it)", what)
		}
	}
	if regexp.MustCompile(`\d+\.\d+\.\d+\.\d+|[0-9a-fA-F]*:[0-9a-fA-F]*:[0-9a-fA-F:]+`).MatchString(got) {
		t.Error("stderr names an address")
	}
	if got != "" {
		t.Errorf("stderr has %d bytes", len(got))
	}
}
