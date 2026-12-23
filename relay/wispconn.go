// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

// Wisp over a link's `net` channel: the phone's internet through this computer. Each `net-open` starts a fresh Wisp
// session (wisp.go's, with policy.go's refusals) over the channel, one packet a message. Wisp has no flow control
// towards the phone, so a session stops reading its hosts while the channel buffers more than netHigh, and goes on
// once it is at netLow or under.

import (
	"context"
	"errors"
	"sync"
	"time"
)

// The net channel's buffered bytes: stop reading the Wisp side above netHigh, go on at netLow or under.
const netHigh, netLow = 4 << 20, 1 << 20

// netQueue: the page's packets waiting for the session; a session keeps up while the page keeps to its credit.
const netQueue = 256

var errNetClosed = errors.New("the net session ended")

// netChannel is what the net carrier uses of a data channel.
type netChannel interface {
	Send([]byte) error
	BufferedAmount() uint64
	SetBufferedAmountLowThreshold(uint64)
	OnBufferedAmountLow(func())
}

// netPipe is one `net` channel: the page's packets in, and the buffer's low mark for the sessions on it.
type netPipe struct {
	ch   netChannel
	in   chan []byte
	done chan struct{}
	once sync.Once

	mu  sync.Mutex
	low chan struct{} // guarded by mu: closed when the buffer comes down to netLow, then a new one
}

func newNetPipe(ch netChannel) *netPipe {
	p := &netPipe{ch: ch, in: make(chan []byte, netQueue), done: make(chan struct{}), low: make(chan struct{})}
	ch.SetBufferedAmountLowThreshold(netLow)
	ch.OnBufferedAmountLow(func() {
		p.mu.Lock()
		close(p.low)
		p.low = make(chan struct{})
		p.mu.Unlock()
	})
	return p
}

// take is a packet from the page; it waits while the session is behind.
func (p *netPipe) take(b []byte) {
	select {
	case p.in <- b:
	case <-p.done:
	}
}

// close ends the pipe and every session on it.
func (p *netPipe) close() { p.once.Do(func() { close(p.done) }) }

// drain drops the packets left from an earlier session.
func (p *netPipe) drain() {
	for {
		select {
		case <-p.in:
		default:
			return
		}
	}
}

func (p *netPipe) lowMark() <-chan struct{} {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.low
}

// session is a carrier for one Wisp session on the pipe.
func (p *netPipe) session() *netCarrier {
	return &netCarrier{p: p, done: make(chan struct{})}
}

// netCarrier carries one Wisp session over a pipe until Close, the pipe's end or a failed send.
type netCarrier struct {
	p    *netPipe
	done chan struct{}
	once sync.Once
}

func (c *netCarrier) Read(ctx context.Context) ([]byte, error) {
	select {
	case b := <-c.p.in:
		return b, nil
	case <-c.done:
	case <-c.p.done:
	case <-ctx.Done():
	}
	return nil, errNetClosed
}

func (c *netCarrier) Write(ctx context.Context, b []byte) error {
	if err := c.room(ctx); err != nil {
		return err
	}
	if err := c.p.ch.Send(b); err != nil {
		c.Close()
		return err
	}
	return nil
}

// room waits while the channel buffers more than netHigh, until it is at netLow or under.
func (c *netCarrier) room(ctx context.Context) error {
	if c.p.ch.BufferedAmount() <= netHigh {
		return c.err(ctx)
	}
	for {
		low := c.p.lowMark()
		if c.p.ch.BufferedAmount() <= netLow {
			return c.err(ctx)
		}
		select {
		case <-low:
		case <-c.done:
		case <-c.p.done:
		case <-ctx.Done():
		case <-time.After(time.Second): // the low mark is an event; this only guards a missed one
		}
		if err := c.err(ctx); err != nil {
			return err
		}
	}
}

func (c *netCarrier) err(ctx context.Context) error {
	select {
	case <-c.done:
	case <-c.p.done:
	case <-ctx.Done():
	default:
		return nil
	}
	return errNetClosed
}

func (c *netCarrier) Close() error {
	c.once.Do(func() { close(c.done) })
	return nil
}
