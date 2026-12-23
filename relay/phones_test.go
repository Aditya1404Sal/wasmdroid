// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakePhone answers each call with call (else {"ok": true}) and close_phone with close (else saved and closed).
type fakePhone struct {
	row   PhoneRow
	call  func(ctx context.Context, tool string, args json.RawMessage, progress func(string)) (json.RawMessage, []byte, *AgentErr)
	close func(ctx context.Context, save bool) (json.RawMessage, *AgentErr)

	mu   sync.Mutex
	seen []string // each call's tool and arguments
}

func newPhone(name, android string) *fakePhone {
	return &fakePhone{row: PhoneRow{Name: name, Android: android, Screen: "1080p", State: "ready", Via: "link", CPUs: 4}}
}

func (f *fakePhone) Call(ctx context.Context, tool string, args json.RawMessage, progress func(string)) (json.RawMessage, []byte, *AgentErr) {
	f.mu.Lock()
	f.seen = append(f.seen, tool+" "+string(args))
	f.mu.Unlock()
	if f.call != nil {
		return f.call(ctx, tool, args, progress)
	}
	return json.RawMessage(`{"ok": true}`), nil, nil
}

func (f *fakePhone) Close(ctx context.Context, save bool) (json.RawMessage, *AgentErr) {
	if f.close != nil {
		return f.close(ctx, save)
	}
	return json.RawMessage(`{"saved": true, "tab": "closed"}`), nil
}

func (f *fakePhone) Row() PhoneRow { return f.row }

func (f *fakePhone) calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.seen...)
}

func handles(p *Phones) []string {
	var hs []string
	for _, r := range p.Rows() {
		hs = append(hs, r.Handle)
	}
	return hs
}

func TestPhonesHandles(t *testing.T) {
	ctx := context.Background()
	p := &Phones{}
	a, b, c, d := newPhone("shopping", "17"), newPhone("shopping", "17"), newPhone("shopping", "17"), newPhone("shopping", "16")
	for _, x := range []struct {
		ph   *fakePhone
		want string
	}{{a, "shopping@17"}, {b, "shopping@17~2"}, {c, "shopping@17~3"}, {d, "shopping@16"}, {a, "shopping@17"}} {
		if got := p.Add(x.ph); got != x.want {
			t.Errorf("Add: %q, want %q", got, x.want)
		}
	}
	if got := strings.Join(handles(p), " "); got != "shopping@17 shopping@17~2 shopping@17~3 shopping@16" {
		t.Errorf("rows %s", got)
	}
	if _, _, err := p.Call(ctx, "shopping@17~2", "snapshot", nil, nil); err != nil {
		t.Fatal(err)
	}
	if len(b.calls()) != 1 || len(a.calls())+len(c.calls()) != 0 {
		t.Errorf("the call went to another phone")
	}

	// A closed handle is no_phone; the next phone of that handle gets it again.
	data, err := p.Close(ctx, "shopping@17~2", true)
	if err != nil || string(data) != `{"saved": true, "tab": "closed"}` {
		t.Fatalf("close: %s %v", data, err)
	}
	if _, _, err := p.Call(ctx, "shopping@17~2", "snapshot", nil, nil); err == nil || err.Code != "no_phone" || !strings.Contains(err.Text, "call list_phones") {
		t.Errorf("a closed handle: %+v", err)
	}
	if _, err := p.Close(ctx, "shopping@17~2", true); err == nil || err.Code != "no_phone" {
		t.Errorf("closed twice: %+v", err)
	}
	if got := p.Add(newPhone("shopping", "17")); got != "shopping@17~2" {
		t.Errorf("a new phone: %q", got)
	}

	// A close the phone refuses keeps the handle; a dropped phone is gone.
	c.close = func(context.Context, bool) (json.RawMessage, *AgentErr) {
		return nil, agentErr("not_allowed", "no allowance")
	}
	if _, err := p.Close(ctx, "shopping@17~3", true); err == nil || err.Code != "not_allowed" {
		t.Errorf("refused close: %+v", err)
	}
	if _, _, err := p.Call(ctx, "shopping@17~3", "snapshot", nil, nil); err != nil {
		t.Errorf("after a refused close: %+v", err)
	}
	p.Drop(c, nil)
	if _, _, err := p.Call(ctx, "shopping@17~3", "snapshot", nil, nil); err == nil || err.Code != "no_phone" {
		t.Errorf("dropped: %+v", err)
	}
	if _, _, err := p.Call(ctx, "nope@17", "snapshot", nil, nil); err == nil || err.Code != "no_phone" {
		t.Errorf("unknown: %+v", err)
	}
	if got := strings.Join(handles(p), " "); got != "shopping@17 shopping@16 shopping@17~2" {
		t.Errorf("rows %s", got)
	}
}

// A phone whose link ended keeps its handle, which answers that end until a new phone takes the handle or close_phone
// forgets it; list_phones leaves it out.
func TestPhonesEndedHandleAnswersItsEnd(t *testing.T) {
	ctx := context.Background()
	p := &Phones{}
	a, b := newPhone("shopping", "17"), newPhone("shopping", "17")
	if h := p.Add(a); h != "shopping@17" {
		t.Fatalf("Add %q", h)
	}
	if h := p.Add(b); h != "shopping@17~2" {
		t.Fatalf("Add %q", h)
	}
	end := agentErr("link_ended", "the person pressed Stop")
	p.Drop(a, end)
	for range 2 {
		if _, _, err := p.Call(ctx, "shopping@17", "snapshot", nil, nil); err != end {
			t.Errorf("a call after the end: %+v", err)
		}
	}
	if len(a.calls()) != 0 {
		t.Errorf("the ended phone was called")
	}
	if got := strings.Join(handles(p), " "); got != "shopping@17~2" {
		t.Errorf("rows %s", got)
	}
	// The next phone of that name takes the handle.
	c := newPhone("shopping", "17")
	if h := p.Add(c); h != "shopping@17" {
		t.Errorf("a new phone: %q", h)
	}
	if _, _, err := p.Call(ctx, "shopping@17", "snapshot", nil, nil); err != nil || len(c.calls()) != 1 {
		t.Errorf("the new phone's call: %+v", err)
	}
	// close_phone of an ended handle forgets it; the phone is not asked.
	b.close = func(context.Context, bool) (json.RawMessage, *AgentErr) {
		t.Errorf("an ended phone was closed")
		return nil, nil
	}
	p.Drop(b, end)
	if data, err := p.Close(ctx, "shopping@17~2", true); err != nil || string(data) != `{"saved":false,"tab":"kept"}` {
		t.Errorf("close: %s %+v", data, err)
	}
	if _, _, err := p.Call(ctx, "shopping@17~2", "snapshot", nil, nil); err == nil || err.Code != "no_phone" {
		t.Errorf("after close: %+v", err)
	}
	// Without an end the handle goes at once.
	p.Drop(c, nil)
	if _, _, err := p.Call(ctx, "shopping@17", "snapshot", nil, nil); err == nil || err.Code != "no_phone" {
		t.Errorf("dropped: %+v", err)
	}
}

// One call at a time per phone: a second waits for the first, inside its own limit; a phone that does not answer in
// time is answered for, and its turn passes on only when it returns.
func TestPhonesOneCallAtATimeWithin55s(t *testing.T) {
	ctx := context.Background()
	p := &Phones{limit: 300 * time.Millisecond}
	ph := newPhone("shopping", "17")
	var inFlight, most atomic.Int32
	release := make(chan struct{}, 10)
	ph.call = func(ctx context.Context, tool string, args json.RawMessage, progress func(string)) (json.RawMessage, []byte, *AgentErr) {
		n := inFlight.Add(1)
		for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
		}
		defer inFlight.Add(-1)
		if tool == "wait" {
			<-release // this phone does not look at ctx
		}
		return json.RawMessage(`{"tool": "` + tool + `"}`), nil, nil
	}
	handle := p.Add(ph)

	type result struct {
		data string
		err  *AgentErr
		took time.Duration
	}
	start := func(tool string) <-chan result {
		r := make(chan result, 1)
		go func() {
			t0 := time.Now()
			data, _, err := p.Call(ctx, handle, tool, nil, nil)
			r <- result{string(data), err, time.Since(t0)}
		}()
		return r
	}

	// The second call waits for the first.
	first := start("wait")
	waitFor(t, func() bool { return inFlight.Load() == 1 })
	second := start("snapshot")
	time.Sleep(100 * time.Millisecond)
	if len(ph.calls()) != 1 {
		t.Fatalf("the second call started beside the first")
	}
	release <- struct{}{}
	if r := <-first; r.err != nil || r.data != `{"tool": "wait"}` {
		t.Fatalf("first: %+v", r)
	}
	if r := <-second; r.err != nil || r.data != `{"tool": "snapshot"}` {
		t.Fatalf("second: %+v", r)
	}

	// A phone that keeps a call past the limit: that call and the one waiting behind it answer timeout in time.
	first = start("wait")
	waitFor(t, func() bool { return inFlight.Load() == 1 })
	second = start("snapshot")
	for _, c := range []<-chan result{first, second} {
		r := <-c
		if r.err == nil || r.err.Code != "timeout" || !strings.Contains(r.err.Text, "55 s") || r.took > 2*time.Second {
			t.Errorf("past the limit: %+v", r)
		}
	}
	if len(ph.calls()) != 3 {
		t.Errorf("the waiting call reached the phone: %v", ph.calls())
	}
	third := start("snapshot")
	time.Sleep(100 * time.Millisecond)
	if len(ph.calls()) != 3 {
		t.Errorf("a call started while the phone still ran one")
	}
	release <- struct{}{}
	if r := <-third; r.err != nil || r.data != `{"tool": "snapshot"}` {
		t.Errorf("after the late answer: %+v", r)
	}
	if most.Load() != 1 {
		t.Errorf("%d calls at once", most.Load())
	}

	// A cancelled call ends at once.
	cctx, cancel := context.WithCancel(ctx)
	ph.call = func(ctx context.Context, tool string, args json.RawMessage, progress func(string)) (json.RawMessage, []byte, *AgentErr) {
		<-ctx.Done()
		return nil, nil, agentErr("link_ended", "gone")
	}
	got := make(chan *AgentErr, 1)
	go func() { _, _, err := p.Call(cctx, handle, "tap", nil, nil); got <- err }()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case err := <-got:
		if err == nil {
			t.Errorf("a cancelled call answered nil")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a cancelled call did not end")
	}
}

// waitFor polls cond for up to 5 s.
func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !cond(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
	}
}
