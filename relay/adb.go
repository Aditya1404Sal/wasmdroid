// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

// adb for the page's phones: while a page's WebSocket on /adb/ offers phone n, the relay listens on
// 127.0.0.1:BasePort+2n for one adb client at a time. Frames [op u8][phone u8][conn u32 LE][payload], as
// unkernel/web/src/adb-wire.ts has them; at most adbWindow bytes per connection go to the page before it credits them.

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

const (
	adbProtocol = "wasmdroid-adb.1"
	adbBasePort = 15555
	adbWindow   = 1 << 20
	adbPhones   = 8
	adbHeader   = 6
	adbReadSize = 64 << 10

	// The page's bytes wait for a client that does not read without holding up the page's other frames: a queue
	// full (adbQueueFull) for adbStall, or over adbQueueMax, closes that client.
	adbQueueFull = adbWindow
	adbQueueMax  = 16 * adbWindow
	adbStall     = 5 * time.Second

	adbOffer     = 1 // page to relay
	adbWithdraw  = 2 // page to relay
	adbListening = 3 // relay to page
	adbBusy      = 4 // relay to page
	adbOpen      = 5 // relay to page
	adbData      = 6 // both ways
	adbCredit    = 7 // page to relay
	adbClose     = 8 // both ways
)

// adbFrame is one frame: port is listening's, credit is credit's, data is data's.
type adbFrame struct {
	op, phone byte
	conn      uint32
	port      uint16
	credit    uint32
	data      []byte
}

func (f adbFrame) encode() []byte {
	b := make([]byte, adbHeader, adbHeader+4+len(f.data))
	b[0], b[1] = f.op, f.phone
	binary.LittleEndian.PutUint32(b[2:], f.conn)
	switch f.op {
	case adbListening:
		b = binary.LittleEndian.AppendUint16(b, f.port)
	case adbCredit:
		b = binary.LittleEndian.AppendUint32(b, f.credit)
	case adbData:
		b = append(b, f.data...)
	}
	return b
}

var (
	errAdbShort = errors.New("adb frame: short")
	errAdbOp    = errors.New("adb frame: unknown op")
)

// decodeAdbFrame reads a frame; data's bytes stay in b.
func decodeAdbFrame(b []byte) (adbFrame, error) {
	if len(b) < adbHeader {
		return adbFrame{}, errAdbShort
	}
	f := adbFrame{op: b[0], phone: b[1], conn: binary.LittleEndian.Uint32(b[2:])}
	p := b[adbHeader:]
	switch f.op {
	case adbOffer, adbWithdraw, adbBusy, adbOpen, adbClose:
	case adbListening:
		if len(p) < 2 {
			return adbFrame{}, errAdbShort
		}
		f.port = binary.LittleEndian.Uint16(p)
	case adbCredit:
		if len(p) < 4 {
			return adbFrame{}, errAdbShort
		}
		f.credit = binary.LittleEndian.Uint32(p)
	case adbData:
		f.data = p
	default:
		return adbFrame{}, errAdbOp
	}
	return f, nil
}

// Adb serves /adb/ WebSockets whose Origin is exactly Origin, several pages at once; a phone is one page's at a time.
type Adb struct {
	Origin   string
	BasePort int                                                 // phone n listens on 127.0.0.1:BasePort+2n
	Phones   int                                                 // phones 0 to Phones-1; 0 is adbPhones
	Listen   func(network, address string) (net.Listener, error) // nil is net.Listen

	stall time.Duration // 0 is adbStall (tests shorten it)
	mu    sync.Mutex
	held  map[int]*adbPage // guarded by mu: the page that holds each phone
}

func (a *Adb) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if req.Header.Get("Upgrade") == "" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusUpgradeRequired)
		io.WriteString(w, "wasmdroid's relay: adb for one page's phones.\n")
		return
	}
	if o := req.Header.Values("Origin"); len(o) != 1 || o[0] != a.Origin {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	if !offersProtocol(req.Header, adbProtocol) {
		http.Error(w, "adb needs the WebSocket protocol "+adbProtocol, http.StatusBadRequest)
		return
	}
	c, err := websocket.Accept(w, req, &websocket.AcceptOptions{Subprotocols: []string{adbProtocol}, InsecureSkipVerify: true, CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return
	}
	c.SetReadLimit(adbHeader + adbWindow)
	ctx, cancel := context.WithCancel(context.Background())
	p := &adbPage{a: a, c: c, ctx: ctx, phones: map[int]*adbPhone{}, conns: map[uint32]*adbConn{}}
	p.run()
	cancel()
	p.end()
	c.CloseNow()
}

// offersProtocol reports whether the client's Sec-WebSocket-Protocol lists name, exactly.
func offersProtocol(h http.Header, name string) bool {
	for _, v := range h.Values("Sec-WebSocket-Protocol") {
		for _, p := range strings.Split(v, ",") {
			if strings.TrimSpace(p) == name {
				return true
			}
		}
	}
	return false
}

func (a *Adb) phones() int {
	if a.Phones > 0 {
		return a.Phones
	}
	return adbPhones
}

func (a *Adb) stallTime() time.Duration {
	if a.stall > 0 {
		return a.stall
	}
	return adbStall
}

func (a *Adb) listen(network, address string) (net.Listener, error) {
	if a.Listen != nil {
		return a.Listen(network, address)
	}
	return net.Listen(network, address)
}

// hold gives phone n to p unless another page holds it.
func (a *Adb) hold(n int, p *adbPage) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.held == nil {
		a.held = map[int]*adbPage{}
	}
	if a.held[n] != nil {
		return false
	}
	a.held[n] = p
	return true
}

func (a *Adb) release(n int, p *adbPage) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.held[n] == p {
		delete(a.held, n)
	}
}

// adbPage is one page's WebSocket: the phones it holds and their clients.
type adbPage struct {
	a   *Adb
	c   *websocket.Conn
	ctx context.Context
	mu  sync.Mutex
	// guarded by mu
	phones   map[int]*adbPhone
	conns    map[uint32]*adbConn
	lastConn uint32
}

// adbPhone is an offered phone: its listener and its one client.
type adbPhone struct {
	n  int
	ln net.Listener
	// guarded by the page's mu
	client *adbConn
	gone   bool
}

// adbConn is an adb client's TCP connection.
type adbConn struct {
	p    *adbPage
	ph   *adbPhone
	id   uint32
	tcp  net.Conn
	more chan struct{} // one slot: the queue has something for toClient
	done chan struct{}
	once sync.Once
	mu   sync.Mutex
	cond sync.Cond // on mu: the window opened or the connection ended
	// guarded by mu
	unacked int      // bytes sent to the page and not yet credited
	queue   [][]byte // the page's bytes for the client, in order; nil: the page's close, after the bytes before it
	queued  int      // bytes in queue and in the write under way
	full    bool     // queued has stayed at adbQueueFull or more since fullGen began
	fullGen int
	closing bool // the page's close is queued
	ended   bool
	quiet   bool // the page knows of the end: no close frame
}

func (p *adbPage) send(f adbFrame) error {
	return p.c.Write(p.ctx, websocket.MessageBinary, f.encode())
}

func (p *adbPage) run() {
	for {
		typ, m, err := p.c.Read(p.ctx)
		if err != nil {
			return
		}
		f, err := decodeAdbFrame(m)
		if typ != websocket.MessageBinary || err != nil {
			continue
		}
		switch f.op {
		case adbOffer:
			p.offer(int(f.phone))
		case adbWithdraw:
			p.withdraw(int(f.phone))
		case adbData:
			if c := p.conn(f); c != nil && len(f.data) > 0 {
				c.put(f.data)
			}
		case adbClose:
			if c := p.conn(f); c != nil {
				c.put(nil)
			}
		case adbCredit:
			if c := p.conn(f); c != nil {
				c.credited(int(f.credit))
			}
		}
	}
}

// conn is the open connection f names, of the phone it names.
func (p *adbPage) conn(f adbFrame) *adbConn {
	p.mu.Lock()
	defer p.mu.Unlock()
	if c := p.conns[f.conn]; c != nil && c.ph.n == int(f.phone) {
		return c
	}
	return nil
}

// offer listens for phone n and answers listening, or busy when the phone is another page's, out of range or its
// port is taken. A page's second offer of a phone it holds answers listening again.
func (p *adbPage) offer(n int) {
	a := p.a
	p.mu.Lock()
	ph := p.phones[n]
	p.mu.Unlock()
	if ph == nil {
		if n >= a.phones() || !a.hold(n, p) {
			p.send(adbFrame{op: adbBusy, phone: byte(n)})
			return
		}
		ln, err := a.listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(a.BasePort+2*n)))
		if err != nil {
			a.release(n, p)
			p.send(adbFrame{op: adbBusy, phone: byte(n)})
			return
		}
		ph = &adbPhone{n: n, ln: ln}
		p.mu.Lock()
		p.phones[n] = ph
		p.mu.Unlock()
		go p.accept(ph)
	}
	port := a.BasePort + 2*n
	if t, ok := ph.ln.Addr().(*net.TCPAddr); ok {
		port = t.Port
	}
	p.send(adbFrame{op: adbListening, phone: byte(n), port: uint16(port)})
}

// withdraw closes phone n's listener and client and lets the phone go; another page's phone is left alone.
func (p *adbPage) withdraw(n int) {
	p.mu.Lock()
	ph := p.phones[n]
	var c *adbConn
	if ph != nil {
		delete(p.phones, n)
		ph.gone = true
		c = ph.client
	}
	p.mu.Unlock()
	if ph == nil {
		return
	}
	ph.ln.Close()
	if c != nil {
		c.end(true)
	}
	p.a.release(n, p)
}

// end withdraws every phone the page holds.
func (p *adbPage) end() {
	p.mu.Lock()
	ns := make([]int, 0, len(p.phones))
	for n := range p.phones {
		ns = append(ns, n)
	}
	p.mu.Unlock()
	for _, n := range ns {
		p.withdraw(n)
	}
}

// accept takes a phone's clients: one at a time, a second is closed at once.
func (p *adbPage) accept(ph *adbPhone) {
	for {
		tcp, err := ph.ln.Accept()
		if err != nil {
			return
		}
		p.mu.Lock()
		if ph.gone || ph.client != nil {
			p.mu.Unlock()
			tcp.Close()
			continue
		}
		p.lastConn++
		c := &adbConn{p: p, ph: ph, id: p.lastConn, tcp: tcp, more: make(chan struct{}, 1), done: make(chan struct{})}
		c.cond.L = &c.mu
		ph.client = c
		p.conns[c.id] = c
		p.mu.Unlock()
		if p.send(adbFrame{op: adbOpen, phone: byte(ph.n), conn: c.id}) != nil {
			c.end(true)
			continue
		}
		go c.toClient()
		go c.fromClient()
	}
}

// put queues the page's bytes for the client (nil: its close) and never waits, so the page's other frames are read.
func (c *adbConn) put(b []byte) {
	c.mu.Lock()
	if c.ended || c.closing {
		c.mu.Unlock()
		return
	}
	if c.queued+len(b) > adbQueueMax {
		c.mu.Unlock()
		c.end(false)
		return
	}
	c.queue = append(c.queue, b)
	c.queued += len(b)
	c.closing = b == nil
	if c.queued >= adbQueueFull && !c.full {
		c.full = true
		c.fullGen++
		gen := c.fullGen
		time.AfterFunc(c.p.a.stallTime(), func() { c.stalled(gen) })
	}
	c.mu.Unlock()
	select {
	case c.more <- struct{}{}:
	default:
	}
}

// stalled closes the client, telling the page, when its queue has stayed full since fullGen gen began.
func (c *adbConn) stalled(gen int) {
	c.mu.Lock()
	still := c.full && c.fullGen == gen
	c.mu.Unlock()
	if still {
		c.end(false)
	}
}

func (c *adbConn) credited(n int) {
	c.mu.Lock()
	c.unacked = max(c.unacked-n, 0)
	c.cond.Signal()
	c.mu.Unlock()
}

func (c *adbConn) toClient() {
	for {
		c.mu.Lock()
		if len(c.queue) == 0 {
			c.mu.Unlock()
			select {
			case <-c.more:
				continue
			case <-c.done:
				return
			}
		}
		b := c.queue[0]
		c.queue[0] = nil
		c.queue = c.queue[1:]
		c.mu.Unlock()
		if b == nil {
			c.end(true)
			return
		}
		_, err := c.tcp.Write(b)
		c.mu.Lock()
		if c.queued -= len(b); c.queued < adbQueueFull {
			c.full = false
		}
		c.mu.Unlock()
		if err != nil {
			c.end(false)
			return
		}
	}
}

// fromClient sends the client's bytes to the page within the window, then close unless the page ended it.
func (c *adbConn) fromClient() {
	buf := make([]byte, adbReadSize)
	for {
		c.mu.Lock()
		for c.unacked >= adbWindow && !c.ended {
			c.cond.Wait()
		}
		room, ended := adbWindow-c.unacked, c.ended
		c.mu.Unlock()
		if ended {
			break
		}
		n, err := c.tcp.Read(buf[:min(room, len(buf))])
		if n > 0 {
			c.mu.Lock()
			c.unacked += n
			c.mu.Unlock()
			if c.p.send(adbFrame{op: adbData, phone: byte(c.ph.n), conn: c.id, data: buf[:n]}) != nil {
				c.end(true)
				return
			}
		}
		if err != nil {
			c.end(false)
			break
		}
	}
	c.mu.Lock()
	quiet := c.quiet
	c.mu.Unlock()
	if !quiet {
		c.p.send(adbFrame{op: adbClose, phone: byte(c.ph.n), conn: c.id})
	}
}

// end closes the client's connection once and frees the phone for the next; quiet: the page knows.
func (c *adbConn) end(quiet bool) {
	c.once.Do(func() {
		c.mu.Lock()
		c.ended, c.quiet = true, quiet
		c.queue = nil
		c.cond.Broadcast()
		c.mu.Unlock()
		close(c.done)
		c.tcp.Close()
		c.p.mu.Lock()
		delete(c.p.conns, c.id)
		if c.ph.client == c {
			c.ph.client = nil
		}
		c.p.mu.Unlock()
	})
}
