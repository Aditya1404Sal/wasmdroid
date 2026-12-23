// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

import (
	"context"
	"net"
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// A host that writes without end is not read while the net channel holds more than 4 MiB, and is again once it is
// down to 1 MiB.
func TestNetBackPressure(t *testing.T) {
	port := tcpServer(t, func(c net.Conn) {
		defer c.Close()
		b := make([]byte, 16<<10)
		for {
			if _, err := c.Write(b); err != nil {
				return
			}
		}
	})
	ch := &fakeChannel{}
	pipe := newNetPipe(ch)
	if ch.threshold != netLow {
		t.Fatalf("threshold %d", ch.threshold)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		serveWisp(ctx, pipe.session(), loopbackOnly)
		close(done)
	}()
	defer func() {
		cancel()
		<-done
		pipe.close()
	}()
	pipe.take(packet(pktConnect, 1, append([]byte{streamTCP, byte(port), byte(port >> 8)}, "127.0.0.1"...)))
	within(t, 5*time.Second, "the host's data", func() bool { return ch.count() > 8 })

	ch.set(netHigh + 1)
	time.Sleep(100 * time.Millisecond) // a write already past the check may still go
	n := ch.count()
	time.Sleep(300 * time.Millisecond)
	if ch.count() != n {
		t.Fatalf("%d more messages while more than 4 MiB wait", ch.count()-n)
	}
	ch.set(netLow + 1<<20) // under 4 MiB, over 1 MiB: still waiting
	time.Sleep(300 * time.Millisecond)
	if ch.count() != n {
		t.Fatalf("%d more messages above 1 MiB", ch.count()-n)
	}
	ch.set(netLow)
	within(t, 2*time.Second, "the host read again at 1 MiB", func() bool { return ch.count() > n+8 })
}

// The relay's own Wisp after its session moved onto a carrier: wisp_test.go's cases over the WebSocket carrier, and a
// text message or one under 5 bytes is still skipped.
func TestWispRelayUnchanged(t *testing.T) {
	for name, f := range map[string]func(*testing.T){
		"Origin": TestOrigin, "TCPStream": TestTCPStream, "HostCloses": TestHostCloses,
		"WebSocketEndClosesStreams": TestWebSocketEndClosesStreams, "UDPStream": TestUDPStream,
		"RefusedTargets": TestRefusedTargets, "InvalidConnect": TestInvalidConnect,
	} {
		t.Run(name, f)
	}
	t.Run("SkipsTextAndShort", func(t *testing.T) {
		srv := relayServer(t, loopbackOnly)
		port := tcpServer(t, func(c net.Conn) {
			defer c.Close()
			c.Write([]byte("hi"))
			c.Read(make([]byte, 1))
		})
		cl := dial(t, srv)
		text := packet(pktConnect, 9, append([]byte{streamTCP, byte(port), byte(port >> 8)}, "127.0.0.1"...))
		if err := cl.c.Write(cl.ctx, websocket.MessageText, text); err != nil {
			t.Fatal(err)
		}
		if err := cl.c.Write(cl.ctx, websocket.MessageBinary, []byte{pktConnect, 1, 0}); err != nil {
			t.Fatal(err)
		}
		cl.connect(streamTCP, 1, "127.0.0.1", port)
		if p := cl.await(pktData, 1); string(p.payload) != "hi" {
			t.Fatalf("got %q", p.payload)
		}
		for _, p := range append(cl.seen, cl.pending...) {
			if p.id == 9 {
				t.Fatalf("a packet for the text message's stream: %+v", p)
			}
		}
	})
}

// Wisp over the page's net channel: a fresh session at each net-open, net-close ends it, its own end says net-closed.
func TestNetServesWispOverTheChannel(t *testing.T) {
	rm := newTestRoom(t)
	pg := newTestPage(t, rm, testSecret)
	pg.autoAccept = true
	l := testLink(rm)
	l.refuse = loopbackOnly // the test's own servers on 127.0.0.1
	connectReady(t, l, pg)
	port := tcpServer(t, func(c net.Conn) {
		buf := make([]byte, 1024)
		for {
			n, err := c.Read(buf)
			if err != nil {
				c.Close()
				return
			}
			c.Write(buf[:n])
		}
	})
	w := pg.wisp(t)
	w.connect(streamTCP, 1, "127.0.0.1", port)
	w.send(pktData, 1, []byte("hello"))
	if p := w.await(pktData, 1); string(p.payload) != "hello" {
		t.Fatalf("echo %q", p.payload)
	}
	// A second net-open is a fresh session: its own CONTINUE, and stream 1 is gone.
	w2 := pg.wisp(t)
	w2.send(pktData, 1, []byte("late"))
	w2.connect(streamTCP, 2, "127.0.0.1", port)
	w2.send(pktData, 2, []byte("again"))
	if p := w2.await(pktData, 2); string(p.payload) != "again" {
		t.Fatalf("second session %q", p.payload)
	}
	pg.ctlSend(bareMsg{"net-close"})
	time.Sleep(200 * time.Millisecond)
	if slices.Contains(pg.got(), "net-closed") {
		t.Errorf("net-closed after the page's own net-close")
	}
	// A session that ends by itself says so.
	w3 := pg.wisp(t)
	l.mu.Lock()
	var r *linkReq
	for _, x := range l.reqs {
		r = x
	}
	l.mu.Unlock()
	r.do(func() {
		if r.wisp != nil {
			r.wisp.Close()
		}
	})
	pg.await("net-closed")
	_ = w3
}

// The phone cannot reach this computer, its networks or the special ranges through the program.
func TestNetRefusesThisComputersNetworks(t *testing.T) {
	rm := newTestRoom(t)
	pg := newTestPage(t, rm, testSecret)
	pg.autoAccept = true
	l := testLink(rm)
	connectReady(t, l, pg)
	reached := make(chan struct{}, 8)
	port := tcpServer(t, func(c net.Conn) {
		c.Close()
		reached <- struct{}{}
	})
	addrs, err := interfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	hosts := []string{"localhost", "127.0.0.1", "::1", "::ffff:127.0.0.1", "0.0.0.0", "64:ff9b::7f00:1", "10.0.0.1", "192.168.1.1", "169.254.169.254", "100.64.0.1", "224.0.0.251"}
	// This computer's own addresses (its LAN), whatever they are.
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLoopback() {
			hosts = append(hosts, n.IP.String())
		}
	}
	w := pg.wisp(t)
	id := uint32(10)
	for _, host := range hosts {
		for _, typ := range []byte{streamTCP, streamUDP} {
			id++
			w.connect(typ, id, host, port)
			w.awaitClose(id, closeUnreachable)
		}
	}
	select {
	case <-reached:
		t.Fatal("a refused target was reached")
	case <-time.After(200 * time.Millisecond):
	}
	if !defaultRefuse(netip.MustParseAddr("127.0.0.1")) {
		t.Fatal("loopback allowed")
	}
}

// wispClient is a Wisp client over the test page's net channel.
type wispClient struct {
	t       *testing.T
	p       *testPage
	pending []pkt
}

// wisp asks the program for a fresh Wisp session (net-open) and takes its first packet, CONTINUE on stream 0.
func (p *testPage) wisp(t *testing.T) *wispClient {
	t.Helper()
	for len(p.netIn) > 0 {
		<-p.netIn
	}
	p.ctlSend(bareMsg{"net-open"})
	w := &wispClient{t: t, p: p}
	if c := w.next(); c.typ != pktContinue || c.id != 0 {
		t.Fatalf("first packet %+v", c)
	}
	return w
}

func (w *wispClient) send(typ byte, id uint32, payload []byte) {
	w.p.mu.Lock()
	net := w.p.ch["net"]
	w.p.mu.Unlock()
	if err := net.Send(packet(typ, id, payload)); err != nil {
		w.t.Fatal(err)
	}
}

func (w *wispClient) connect(typ byte, id uint32, host string, port int) {
	w.send(pktConnect, id, append([]byte{typ, byte(port), byte(port >> 8)}, host...))
}

func (w *wispClient) next() pkt {
	w.t.Helper()
	select {
	case m := <-w.p.netIn:
		if len(m) < 5 {
			w.t.Fatalf("short packet %x", m)
		}
		return pkt{m[0], uint32(m[1]) | uint32(m[2])<<8 | uint32(m[3])<<16 | uint32(m[4])<<24, m[5:]}
	case <-time.After(10 * time.Second):
		w.t.Fatal("no Wisp packet in 10 s")
	}
	return pkt{}
}

func (w *wispClient) await(typ byte, id uint32) pkt {
	w.t.Helper()
	for i, p := range w.pending {
		if p.typ == typ && p.id == id {
			w.pending = append(w.pending[:i], w.pending[i+1:]...)
			return p
		}
	}
	for {
		p := w.next()
		if p.typ == typ && p.id == id {
			return p
		}
		w.pending = append(w.pending, p)
	}
}

func (w *wispClient) awaitClose(id uint32, reason byte) {
	w.t.Helper()
	if p := w.await(pktClose, id); len(p.payload) != 1 || p.payload[0] != reason {
		w.t.Fatalf("stream %d: CLOSE %x, want %#x", id, p.payload, reason)
	}
}
