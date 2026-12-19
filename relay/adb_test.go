// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// The tests' phones 0..7 listen on 15575..15589, never on the owner's 15555..15569.
const testAdbBase = 15575

// The same vectors as unkernel/web/test/adb-wire.test.ts.
func TestAdbFrameVectors(t *testing.T) {
	for _, v := range []struct {
		f   adbFrame
		hex string
	}{
		{adbFrame{op: adbOffer, phone: 0}, "010000000000"},
		{adbFrame{op: adbOffer, phone: 1}, "010100000000"},
		{adbFrame{op: adbOffer, phone: 7}, "010700000000"},
		{adbFrame{op: adbWithdraw, phone: 0}, "020000000000"},
		{adbFrame{op: adbListening, phone: 0, port: 15555}, "030000000000c33c"},
		{adbFrame{op: adbBusy, phone: 0}, "040000000000"},
		{adbFrame{op: adbOpen, phone: 0, conn: 1}, "050001000000"},
		{adbFrame{op: adbData, phone: 0, conn: 1, data: []byte("OK")}, "0600010000004f4b"},
		{adbFrame{op: adbCredit, phone: 0, conn: 1, credit: 65536}, "07000100000000000100"},
		{adbFrame{op: adbClose, phone: 0, conn: 1}, "080001000000"},
	} {
		if got := hex.EncodeToString(v.f.encode()); got != v.hex {
			t.Errorf("%+v: %s, want %s", v.f, got, v.hex)
		}
		b, _ := hex.DecodeString(v.hex)
		if f, err := decodeAdbFrame(b); err != nil || !reflect.DeepEqual(f, v.f) {
			t.Errorf("%s: %+v %v, want %+v", v.hex, f, err, v.f)
		}
	}
	// Short frames and unknown ops.
	for _, h := range []string{"", "01", "0100000000", "0300000000003c", "070001000000000001", "000000000000", "090000000000", "ff0000000000"} {
		b, _ := hex.DecodeString(h)
		if f, err := decodeAdbFrame(b); err == nil {
			t.Errorf("%q decoded as %+v", h, f)
		}
	}
}

func TestAdbOriginAndProtocol(t *testing.T) {
	srv, _ := adbServer(t, testAdbBase)
	upgrade := func(path, origin, protocol string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		for k, v := range map[string]string{"Connection": "Upgrade", "Upgrade": "websocket", "Sec-WebSocket-Version": "13", "Sec-WebSocket-Key": "dGhlIHNhbXBsZSBub25jZQ=="} {
			req.Header.Set(k, v)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if protocol != "" {
			req.Header.Set("Sec-WebSocket-Protocol", protocol)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode, res.Header.Get("Sec-WebSocket-Protocol")
	}
	for _, c := range []struct {
		origin, protocol string
		want             int
	}{
		{page, adbProtocol, http.StatusSwitchingProtocols},
		{page, "wisp, " + adbProtocol, http.StatusSwitchingProtocols},
		{"https://evil.example", adbProtocol, http.StatusForbidden},
		{"", adbProtocol, http.StatusForbidden},
		{"http://wasmdroid.dev", adbProtocol, http.StatusForbidden},
		{page, "", http.StatusBadRequest},
		{page, "wisp", http.StatusBadRequest},
		{page, "wasmdroid-adb.2", http.StatusBadRequest},
	} {
		code, proto := upgrade("/adb/", c.origin, c.protocol)
		if code != c.want {
			t.Errorf("Origin %q, protocol %q: %d, want %d", c.origin, c.protocol, code, c.want)
		}
		if code == http.StatusSwitchingProtocols && proto != adbProtocol {
			t.Errorf("protocol %q: answered %q", c.protocol, proto)
		}
	}
	// A plain GET is told what the path is; every other path still serves Wisp.
	res, err := http.Get(srv.URL + "/adb/")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusUpgradeRequired {
		t.Errorf("plain GET /adb/: %d", res.StatusCode)
	}
	dial(t, srv)
}

func TestAdbListensOnlyWhileOffered(t *testing.T) {
	srv, _ := adbServer(t, testAdbBase)
	mustBeFree(t, testAdbBase)
	tb := adbDial(t, srv)
	tb.quiet(100 * time.Millisecond)
	mustBeFree(t, testAdbBase)
	tb.offer(0, testAdbBase)
	c := dialPort(t, testAdbBase)
	tb.expect(adbOpen, 0)
	// A withdraw closes the phone's client and its port.
	tb.send(adbFrame{op: adbWithdraw, phone: 0})
	expectEOF(t, c)
	waitRefused(t, testAdbBase)
	// So does the end of the page's WebSocket.
	tb.offer(0, testAdbBase)
	c = dialPort(t, testAdbBase)
	tb.expect(adbOpen, 0)
	tb.c.Close(websocket.StatusNormalClosure, "")
	expectEOF(t, c)
	waitRefused(t, testAdbBase)
}

func TestAdbOneClientAtATime(t *testing.T) {
	srv, _ := adbServer(t, testAdbBase)
	tb := adbDial(t, srv)
	tb.offer(0, testAdbBase)
	a := dialPort(t, testAdbBase)
	open := tb.expect(adbOpen, 0)
	b := dialPort(t, testAdbBase)
	expectEOF(t, b)
	tb.quiet(200 * time.Millisecond)
	// The first client still carries bytes both ways.
	if _, err := a.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	if got := tb.read(0, open.conn, 4); string(got) != "ping" {
		t.Fatalf("got %q", got)
	}
	tb.send(adbFrame{op: adbData, phone: 0, conn: open.conn, data: []byte("pong")})
	if got := readN(t, a, 4); string(got) != "pong" {
		t.Fatalf("client got %q", got)
	}
	// Once it is gone, the next client is taken, on a new conn.
	a.Close()
	if f := tb.expect(adbClose, 0); f.conn != open.conn {
		t.Fatalf("close of conn %d, want %d", f.conn, open.conn)
	}
	c := dialPort(t, testAdbBase)
	next := tb.expect(adbOpen, 0)
	if next.conn == open.conn {
		t.Fatalf("conn %d again", next.conn)
	}
	// The page's close ends the client after the bytes before it, and frees the phone for the next client.
	tb.send(adbFrame{op: adbData, phone: 0, conn: next.conn, data: []byte("bye")})
	tb.send(adbFrame{op: adbClose, phone: 0, conn: next.conn})
	if got := readN(t, c, 3); string(got) != "bye" {
		t.Fatalf("client got %q", got)
	}
	expectEOF(t, c)
	dialPort(t, testAdbBase)
	if f := tb.expect(adbOpen, 0); f.conn == next.conn {
		t.Fatalf("conn %d again", f.conn)
	}
}

func TestAdbBusyWhenThePortIsTaken(t *testing.T) {
	srv, _ := adbServer(t, testAdbBase)
	mustBeFree(t, testAdbBase)
	ln, err := net.Listen("tcp", adbAddr(testAdbBase))
	if err != nil {
		t.Fatalf("127.0.0.1:%d: %v", testAdbBase, err)
	}
	defer ln.Close()
	tb := adbDial(t, srv)
	tb.send(adbFrame{op: adbOffer, phone: 0})
	tb.expect(adbBusy, 0)
	tb.offer(1, testAdbBase+2)
	ln.Close()
	tb.offer(0, testAdbBase)
}

func TestAdbBusyForASecondPage(t *testing.T) {
	srv, _ := adbServer(t, testAdbBase)
	one, two := adbDial(t, srv), adbDial(t, srv)
	one.offer(0, testAdbBase)
	two.send(adbFrame{op: adbOffer, phone: 0})
	two.expect(adbBusy, 0)
	two.offer(1, testAdbBase+2)
	// The second page's withdraw of phone 0 leaves the first page's phone 0 alone.
	two.send(adbFrame{op: adbWithdraw, phone: 0})
	two.send(adbFrame{op: adbOffer, phone: 0})
	two.expect(adbBusy, 0)
	c := dialPort(t, testAdbBase)
	one.expect(adbOpen, 0)
	// Once the first page withdraws it, the second gets it.
	one.send(adbFrame{op: adbWithdraw, phone: 0})
	expectEOF(t, c)
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		two.send(adbFrame{op: adbOffer, phone: 0})
		if f := two.next(); f.op == adbListening && f.phone == 0 && f.port == testAdbBase {
			break
		} else if f.op != adbBusy || time.Now().After(deadline) {
			t.Fatalf("offer after the withdraw: %+v", f)
		}
	}
	dialPort(t, testAdbBase)
	two.expect(adbOpen, 0)
	one.quiet(100 * time.Millisecond)
}

func TestAdbSeveralPagesEachTheirPhone(t *testing.T) {
	srv, _ := adbServer(t, testAdbBase)
	phones := []int{0, 1, 7}
	tabs := make([]*tab, len(phones))
	clients := make([]net.Conn, len(phones))
	for i, n := range phones {
		tabs[i] = adbDial(t, srv)
		tabs[i].offer(n, testAdbBase+2*n)
	}
	for i, n := range phones {
		clients[i] = dialPort(t, testAdbBase+2*n)
		open := tabs[i].expect(adbOpen, n)
		word := "phone " + strconv.Itoa(n)
		if _, err := clients[i].Write([]byte(word)); err != nil {
			t.Fatal(err)
		}
		if got := tabs[i].read(n, open.conn, len(word)); string(got) != word {
			t.Fatalf("phone %d's page got %q", n, got)
		}
	}
	for _, tb := range tabs {
		tb.quiet(100 * time.Millisecond)
	}
	// Closing the second page's WebSocket closes phone 1's port and client only.
	tabs[1].c.Close(websocket.StatusNormalClosure, "")
	expectEOF(t, clients[1])
	waitRefused(t, testAdbBase+2)
	for _, i := range []int{0, 2} {
		if _, err := clients[i].Write([]byte("still")); err != nil {
			t.Fatal(err)
		}
		f := tabs[i].expect(adbData, phones[i])
		if got := tabs[i].read(phones[i], f.conn, 5-len(f.data)); string(f.data)+string(got) != "still" {
			t.Fatalf("phone %d's page got %q", phones[i], string(f.data)+string(got))
		}
	}
}

func TestAdbPhoneOutOfRange(t *testing.T) {
	var mu sync.Mutex
	var listens []string
	srv, _ := adbServer(t, testAdbBase, func(a *Adb) {
		a.Listen = func(network, address string) (net.Listener, error) {
			mu.Lock()
			listens = append(listens, address)
			mu.Unlock()
			return net.Listen(network, address)
		}
	})
	tb := adbDial(t, srv)
	for _, n := range []int{8, 9, 255} {
		tb.send(adbFrame{op: adbOffer, phone: byte(n)})
		tb.expect(adbBusy, n)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(listens) != 0 {
		t.Fatalf("listened on %q", listens)
	}
}

// 4 MiB each way at once: order kept, and never more than adbWindow bytes toward the page that it has not credited.
func TestAdbBytesBothWaysWithinTheWindow(t *testing.T) {
	const size = 4 << 20
	srv, _ := adbServer(t, testAdbBase)
	tb := adbDial(t, srv)
	tb.offer(0, testAdbBase)
	cl := dialPort(t, testAdbBase)
	conn := tb.expect(adbOpen, 0).conn
	up, down := make([]byte, size), make([]byte, size)
	rand.NewChaCha8([32]byte{1}).Read(up)
	rand.NewChaCha8([32]byte{2}).Read(down)

	// The client writes up and reads down; the page writes down in frames of varied sizes.
	errs := make(chan error, 3)
	go func() {
		for b := up; len(b) > 0; {
			n := min(len(b), 1+len(b)%70000)
			if _, err := cl.Write(b[:n]); err != nil {
				errs <- fmt.Errorf("client write: %w", err)
				return
			}
			b = b[n:]
		}
		errs <- nil
	}()
	go func() {
		got := make([]byte, size)
		cl.SetReadDeadline(time.Now().Add(60 * time.Second))
		if _, err := io.ReadFull(cl, got); err != nil {
			errs <- fmt.Errorf("client read: %w", err)
		} else if !bytes.Equal(got, down) {
			errs <- fmt.Errorf("the client's bytes differ from the page's")
		} else {
			errs <- nil
		}
	}()
	go func() {
		for b := down; len(b) > 0; {
			n := min(len(b), 1+len(b)%50000)
			if err := tb.c.Write(tb.ctx, websocket.MessageBinary, adbFrame{op: adbData, phone: 0, conn: conn, data: b[:n]}.encode()); err != nil {
				errs <- fmt.Errorf("page write: %w", err)
				return
			}
			b = b[n:]
		}
		errs <- nil
	}()

	// The page withholds its credit until a whole window is out, sees nothing more come, then credits as it reads.
	var got []byte
	unacked, held := 0, true
	for len(got) < size {
		f := tb.next()
		if f.op != adbData || f.phone != 0 || f.conn != conn {
			t.Fatalf("frame %+v", f)
		}
		got = append(got, f.data...)
		if unacked += len(f.data); unacked > adbWindow {
			t.Fatalf("%d bytes not credited, over the window %d", unacked, adbWindow)
		}
		if held {
			if unacked < adbWindow {
				continue
			}
			tb.quiet(200 * time.Millisecond)
			held = false
		}
		tb.send(adbFrame{op: adbCredit, phone: 0, conn: conn, credit: uint32(unacked)})
		unacked = 0
	}
	if held {
		t.Fatal("the window never filled")
	}
	if !bytes.Equal(got, up) {
		t.Fatal("the page's bytes differ from the client's")
	}
	for range 3 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	cl.Close()
	if f := tb.expect(adbClose, 0); f.conn != conn {
		t.Fatalf("close of conn %d, want %d", f.conn, conn)
	}
}

// adbServer serves what main serves, with phone 0 on base; with sets the Adb's fields first. Its cleanup runs after
// the tabs' own and waits until no phone is held, so the next test finds the ports free.
func adbServer(t *testing.T, base int, with ...func(*Adb)) (*httptest.Server, *Adb) {
	t.Helper()
	s := newServer(page, base)
	for _, f := range with {
		f(s.adb)
	}
	srv := httptest.NewServer(s)
	t.Cleanup(func() {
		waitUntil(t, "every phone let go", func() bool {
			s.adb.mu.Lock()
			defer s.adb.mu.Unlock()
			return len(s.adb.held) == 0
		})
		srv.Close()
	})
	return srv, s.adb
}

// tab stands in for a page's tab: its /adb/ WebSocket and the frames read from it, in order.
type tab struct {
	t      *testing.T
	c      *websocket.Conn
	ctx    context.Context
	frames chan adbFrame
}

func adbDial(t *testing.T, srv *httptest.Server) *tab {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	c, res, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/adb/", &websocket.DialOptions{
		HTTPHeader:   http.Header{"Origin": {page}},
		Subprotocols: []string{adbProtocol},
	})
	if err != nil {
		t.Fatal(err)
	}
	if p := res.Header.Get("Sec-WebSocket-Protocol"); p != adbProtocol {
		t.Fatalf("protocol %q", p)
	}
	c.SetReadLimit(adbHeader + adbWindow)
	t.Cleanup(func() { c.CloseNow() })
	tb := &tab{t: t, c: c, ctx: ctx, frames: make(chan adbFrame, 1024)}
	go func() {
		defer close(tb.frames)
		for {
			_, m, err := c.Read(ctx)
			if err != nil {
				return
			}
			f, err := decodeAdbFrame(m)
			if err != nil {
				f = adbFrame{data: m} // op 0: no frame the tests expect
			}
			tb.frames <- f
		}
	}()
	return tb
}

func (tb *tab) send(f adbFrame) {
	tb.t.Helper()
	if err := tb.c.Write(tb.ctx, websocket.MessageBinary, f.encode()); err != nil {
		tb.t.Fatal(err)
	}
}

func (tb *tab) next() adbFrame {
	tb.t.Helper()
	select {
	case f, ok := <-tb.frames:
		if !ok {
			tb.t.Fatal("the WebSocket ended")
		}
		return f
	case <-time.After(10 * time.Second):
		tb.t.Fatal("no frame in 10 s")
	}
	return adbFrame{}
}

// expect takes the next frame: it must be op for phone n.
func (tb *tab) expect(op byte, n int) adbFrame {
	tb.t.Helper()
	f := tb.next()
	if f.op != op || int(f.phone) != n {
		tb.t.Fatalf("frame %+v, want op %d for phone %d", f, op, n)
	}
	return f
}

// read takes data frames of phone n's conn until it has size bytes.
func (tb *tab) read(n int, conn uint32, size int) []byte {
	tb.t.Helper()
	var b []byte
	for len(b) < size {
		f := tb.expect(adbData, n)
		if f.conn != conn {
			tb.t.Fatalf("data for conn %d, want %d", f.conn, conn)
		}
		b = append(b, f.data...)
	}
	return b
}

// quiet checks that no frame comes for d.
func (tb *tab) quiet(d time.Duration) {
	tb.t.Helper()
	select {
	case f, ok := <-tb.frames:
		if ok {
			tb.t.Fatalf("unexpected frame %+v", f)
		}
		tb.t.Fatal("the WebSocket ended")
	case <-time.After(d):
	}
}

// offer offers phone n: the relay must answer that it listens on port.
func (tb *tab) offer(n, port int) {
	tb.t.Helper()
	tb.send(adbFrame{op: adbOffer, phone: byte(n)})
	switch f := tb.next(); {
	case f.op == adbBusy && int(f.phone) == n:
		tb.t.Fatalf("phone %d is busy: does another program use 127.0.0.1:%d? These tests need ports %d-%d free.", n, port, testAdbBase, testAdbBase+14)
	case f.op != adbListening || int(f.phone) != n || int(f.port) != port:
		tb.t.Fatalf("frame %+v, want listening on %d for phone %d", f, port, n)
	}
}

func adbAddr(port int) string { return net.JoinHostPort("127.0.0.1", strconv.Itoa(port)) }

// mustBeFree checks that nothing listens on port before the test listens there.
func mustBeFree(t *testing.T, port int) {
	t.Helper()
	if c, err := net.DialTimeout("tcp", adbAddr(port), time.Second); err == nil {
		c.Close()
		t.Fatalf("something listens on 127.0.0.1:%d: these tests need ports %d-%d free", port, testAdbBase, testAdbBase+14)
	}
}

func dialPort(t *testing.T, port int) net.Conn {
	t.Helper()
	c, err := net.DialTimeout("tcp", adbAddr(port), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

// waitRefused waits until nothing listens on port.
func waitRefused(t *testing.T, port int) {
	t.Helper()
	waitUntil(t, fmt.Sprintf("127.0.0.1:%d closed", port), func() bool {
		c, err := net.DialTimeout("tcp", adbAddr(port), time.Second)
		if err != nil {
			return true
		}
		c.Close()
		return false
	})
}

// expectEOF checks that the relay closed c: a read ends without bytes and without the deadline.
func expectEOF(t *testing.T, c net.Conn) {
	t.Helper()
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	n, err := c.Read(make([]byte, 1))
	if n != 0 || err == nil {
		t.Fatalf("read %d bytes, %v: still open", n, err)
	}
	if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Fatal("still open after 5 s")
	}
}

func readN(t *testing.T, c net.Conn, n int) []byte {
	t.Helper()
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	b := make([]byte, n)
	if _, err := io.ReadFull(c, b); err != nil {
		t.Fatal(err)
	}
	return b
}

func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("not within 5 s: %s", what)
		}
	}
}

// A client that never reads must not hold up the page's other frames: its withdraw still closes the port.
func TestAdbStalledClientLeavesWithdrawRead(t *testing.T) {
	srv, _ := adbServer(t, testAdbBase)
	tb := adbDial(t, srv)
	_, _, sent := stallClient(t, tb, 16<<20)
	go func() {
		<-sent
		tb.c.Write(tb.ctx, websocket.MessageBinary, adbFrame{op: adbWithdraw, phone: 0}.encode())
	}()
	waitRefused(t, testAdbBase)
}

// The same for the end of the page's WebSocket.
func TestAdbStalledClientLeavesTheEndRead(t *testing.T) {
	srv, _ := adbServer(t, testAdbBase)
	tb := adbDial(t, srv)
	_, _, sent := stallClient(t, tb, 16<<20)
	select {
	case <-sent:
	case <-time.After(3 * time.Second):
	}
	tb.c.CloseNow()
	waitRefused(t, testAdbBase)
}

// stallClient offers phone 0 and connects a client that never reads; the page then sends it size bytes in 64 KiB
// frames from another goroutine. It returns the client, its conn and a channel closed once those frames are written.
func stallClient(t *testing.T, tb *tab, size int) (net.Conn, uint32, <-chan struct{}) {
	t.Helper()
	tb.offer(0, testAdbBase)
	cl := dialPort(t, testAdbBase)
	conn := tb.expect(adbOpen, 0).conn
	sent := make(chan struct{})
	go func() {
		defer close(sent)
		frame := adbFrame{op: adbData, phone: 0, conn: conn, data: make([]byte, 64<<10)}.encode()
		for range size / (64 << 10) {
			if tb.c.Write(tb.ctx, websocket.MessageBinary, frame) != nil {
				return
			}
		}
	}()
	return cl, conn, sent
}

// A client whose queue stays full past the stall time is closed and the page told; the phone takes the next client.
func TestAdbStalledClientIsClosedAfterAWhile(t *testing.T) {
	srv, _ := adbServer(t, testAdbBase, func(a *Adb) { a.stall = 300 * time.Millisecond })
	tb := adbDial(t, srv)
	start := time.Now()
	cl, conn, _ := stallClient(t, tb, 8<<20)
	expectClosedAfterStall(t, tb, cl, conn)
	if d := time.Since(start); d < 300*time.Millisecond {
		t.Fatalf("closed after %v, before the stall time", d)
	}
	dialPort(t, testAdbBase)
	if f := tb.expect(adbOpen, 0); f.conn == conn {
		t.Fatalf("conn %d again", f.conn)
	}
}

// More than adbQueueMax queued closes the client at once, whatever the stall time.
func TestAdbOverfullQueueClosesTheClient(t *testing.T) {
	srv, _ := adbServer(t, testAdbBase, func(a *Adb) { a.stall = time.Hour })
	tb := adbDial(t, srv)
	cl, conn, _ := stallClient(t, tb, adbQueueMax+8<<20)
	expectClosedAfterStall(t, tb, cl, conn)
}

// expectClosedAfterStall waits for the relay's close of conn (nothing else may come first); the client, reading at
// last, gets what the relay had written and then its end.
func expectClosedAfterStall(t *testing.T, tb *tab, cl net.Conn, conn uint32) {
	t.Helper()
	if f := tb.expect(adbClose, 0); f.conn != conn {
		t.Fatalf("close of conn %d, want %d", f.conn, conn)
	}
	cl.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.Copy(io.Discard, cl); err != nil {
		if ne, ok := err.(net.Error); ok && ne.Timeout() {
			t.Fatal("the client stayed open")
		}
	}
}
