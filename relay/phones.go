// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

// The phones this program holds, by handle, each with its own queue: one call at a time per phone, while calls to two
// phones run side by side. Every call answers within callLimit, also one that waited for the call before it.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"
)

// callLimit: every tool answers within it, under the 60 s call limit common in clients.
const callLimit = 55 * time.Second

// AgentErr is a tool's error: a code of the page's AgentCode, the text that says what to do next, and data such as
// the refs of near matches.
type AgentErr struct {
	Code, Text string
	Data       json.RawMessage
}

func agentErr(code, format string, a ...any) *AgentErr {
	return &AgentErr{Code: code, Text: fmt.Sprintf(format, a...)}
}

// Phone is a phone this program holds: one linked to a person's tab, or one it opened. Phones compares them with ==,
// so a Phone is a pointer.
type Phone interface {
	// Call runs one tool on the phone; it ends when ctx does.
	Call(ctx context.Context, tool string, args json.RawMessage, progress func(string)) (data json.RawMessage, image []byte, err *AgentErr)
	// Close is close_phone: an opened phone's tab closes, a linked phone is let go. Its answer is close_phone's.
	Close(ctx context.Context, save bool) (json.RawMessage, *AgentErr)
	Row() PhoneRow
}

// PhoneRow is a phone's row in list_phones. Via: "link" | "opened"; State: one of list_phones' states in tools.json.
type PhoneRow struct {
	Name, Android, Screen, State, Via string
	Lite                              bool
	CPUs                              int
}

// Phones holds the handles; the zero value holds none.
type Phones struct {
	limit time.Duration // 0 is callLimit (tests shorten it)

	mu   sync.Mutex
	held []*heldPhone // guarded by mu, in the order they came
}

type heldPhone struct {
	handle string
	ph     Phone
	turn   chan struct{} // full while a call runs on the phone
	ended  *AgentErr     // guarded by Phones.mu: the link's end, which the handle answers until it is taken or closed
}

// answer is what a phone gave: a tool's data and picture, or its error.
type answer struct {
	data  json.RawMessage
	image []byte
	err   *AgentErr
}

// Add holds ph as <name>@<android>, or with ~2, ~3 when this program holds a phone of that handle already. A phone it
// holds keeps its handle; an ended phone's handle goes to the new one.
func (p *Phones) Add(ph Phone) string {
	r := ph.Row()
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, h := range p.held {
		if h.ph == ph && h.ended == nil {
			return h.handle
		}
	}
	base := r.Name + "@" + r.Android
	handle := base
	for n := 2; ; n++ {
		h := p.find(handle)
		if h == nil {
			break
		}
		if h.ended != nil {
			p.remove(h)
			break
		}
		handle = base + "~" + strconv.Itoa(n)
	}
	p.held = append(p.held, &heldPhone{handle: handle, ph: ph, turn: make(chan struct{}, 1)})
	return handle
}

// Drop lets go of ph without a call, as when its link ended. With end, its handle answers end until a new phone takes
// the handle or close_phone forgets it; without, it answers no_phone.
func (p *Phones) Drop(ph Phone, end *AgentErr) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, h := range p.held {
		if h.ph == ph {
			if end != nil {
				h.ended = end
			} else {
				p.remove(h)
			}
			return
		}
	}
}

// remove needs p.mu.
func (p *Phones) remove(h *heldPhone) {
	for i, x := range p.held {
		if x == h {
			p.held = append(p.held[:i:i], p.held[i+1:]...)
			return
		}
	}
}

// endOf is a held phone's end, nil while it holds.
func (p *Phones) endOf(h *heldPhone) *AgentErr {
	p.mu.Lock()
	defer p.mu.Unlock()
	return h.ended
}

// heldRow is a held phone's row with its handle.
type heldRow struct {
	Handle string
	PhoneRow
}

// Rows are the held phones in the order they came.
func (p *Phones) Rows() []heldRow {
	p.mu.Lock()
	held := append([]*heldPhone(nil), p.held...)
	p.mu.Unlock()
	rows := make([]heldRow, 0, len(held))
	for _, h := range held {
		if p.endOf(h) == nil {
			rows = append(rows, heldRow{h.handle, h.ph.Row()})
		}
	}
	return rows
}

// Call runs a tool on the phone of that handle after the call before it, within callLimit.
func (p *Phones) Call(ctx context.Context, handle, tool string, args json.RawMessage, progress func(string)) (json.RawMessage, []byte, *AgentErr) {
	a := p.run(ctx, handle, func(ctx context.Context, ph Phone) answer {
		data, image, err := ph.Call(ctx, tool, args, progress)
		return answer{data, image, err}
	})
	return a.data, a.image, a.err
}

// Close is close_phone in the phone's queue; once the phone closed, its handle answers no_phone. An ended phone's
// handle is forgotten, and its tab was the person's.
func (p *Phones) Close(ctx context.Context, handle string, save bool) (json.RawMessage, *AgentErr) {
	p.mu.Lock()
	if h := p.find(handle); h != nil && h.ended != nil {
		p.remove(h)
		p.mu.Unlock()
		return json.RawMessage(`{"saved":false,"tab":"kept"}`), nil
	}
	p.mu.Unlock()
	a := p.run(ctx, handle, func(ctx context.Context, ph Phone) answer {
		data, err := ph.Close(ctx, save)
		if err == nil {
			p.Drop(ph, nil)
		}
		return answer{data: data, err: err}
	})
	return a.data, a.err
}

// run waits for the phone's turn and runs f, both within the limit. The turn passes on only when f returns, also after
// the limit answered for it: one call at a time.
func (p *Phones) run(ctx context.Context, handle string, f func(context.Context, Phone) answer) answer {
	h := p.lookup(handle)
	if h == nil {
		return answer{err: noPhone(handle)}
	}
	if end := p.endOf(h); end != nil {
		return answer{err: end}
	}
	limit := p.limit
	if limit <= 0 {
		limit = callLimit
	}
	// run returns when f did or when ctx ended, so f's ctx lives as long as f needs it.
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	select {
	case h.turn <- struct{}{}:
	case <-ctx.Done():
		return answer{err: ended(ctx, "an earlier call on this phone still ran after 55 s: call again")}
	}
	if p.lookup(handle) != h {
		<-h.turn
		return answer{err: noPhone(handle)}
	}
	if end := p.endOf(h); end != nil {
		<-h.turn
		return answer{err: end}
	}
	done := make(chan answer, 1)
	go func() {
		a := f(ctx, h.ph)
		<-h.turn
		done <- a
	}()
	select {
	case a := <-done:
		return a
	case <-ctx.Done():
		return answer{err: ended(ctx, "the phone did not answer within 55 s: call again")}
	}
}

func (p *Phones) lookup(handle string) *heldPhone {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.find(handle)
}

// find needs p.mu.
func (p *Phones) find(handle string) *heldPhone {
	for _, h := range p.held {
		if h.handle == handle {
			return h
		}
	}
	return nil
}

func noPhone(handle string) *AgentErr {
	return agentErr("no_phone", "this program holds no phone %q (its tab may have closed): call list_phones", handle)
}

// ended is the answer of a call whose ctx ended: text at its limit; a cancelled call's answer goes to nobody.
func ended(ctx context.Context, text string) *AgentErr {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return &AgentErr{Code: "timeout", Text: text}
	}
	return &AgentErr{Code: "timeout", Text: "the call was cancelled"}
}
