// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
	"testing"
	"time"
)

// bigInfo is a file's facts with a size over 4 GiB.
type bigInfo struct{ os.FileInfo }

func (bigInfo) Size() int64 { return fileMax + 1 }

// install_app refuses a path that is no package file before anything is sent; a good file goes as its head and parts.
func TestFileRefusals(t *testing.T) {
	rm := newTestRoom(t)
	pg := newTestPage(t, rm, testSecret)
	pg.autoAccept = true
	l := testLink(rm)
	_, ph := connectReady(t, l, pg)

	dir := t.TempDir()
	write := func(name string, b []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	good := append([]byte("PK\x03\x04"), bytes.Repeat([]byte("wasmdroid "), 3*partMax/10+7)...)
	goodPath := write("shop.apk", good)
	if err := os.Mkdir(filepath.Join(dir, "folder.apk"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/dev/zero", filepath.Join(dir, "zero.apk")); err != nil {
		t.Fatal(err)
	}
	big := write("big.apk", good)
	fileStat = func(f *os.File) (os.FileInfo, error) {
		st, err := f.Stat()
		if err == nil && f.Name() == big {
			return bigInfo{st}, nil
		}
		return st, err
	}
	t.Cleanup(func() { fileStat = (*os.File).Stat })

	for what, path := range map[string]string{
		"a relative path":     "shop.apk",
		"a folder":            filepath.Join(dir, "folder.apk"),
		"a link to /dev/zero": filepath.Join(dir, "zero.apk"),
		"a .txt":              write("notes.txt", good),
		"a file without PK":   write("plain.apk", []byte("no zip at all")),
		"one over 4 GiB":      big,
		"no file":             filepath.Join(dir, "missing.apk"),
	} {
		args, _ := json.Marshal(map[string]string{"path": path})
		_, _, err := ph.Call(context.Background(), "install_app", args, nil)
		if err == nil || err.Code != "file_refused" {
			t.Errorf("%s: %+v", what, err)
		}
	}
	time.Sleep(200 * time.Millisecond)
	pg.mu.Lock()
	calls, heads, sent := len(pg.calls), len(pg.heads), len(pg.fileBytes)
	pg.mu.Unlock()
	if calls != 0 || heads != 0 || sent != 0 {
		t.Fatalf("sent for a refused file: %d calls, %d heads, %d bytes", calls, heads, sent)
	}

	// A good file: the call names its name, size and SHA-256; its head, then its bytes on file.
	pg.setAnswer(func(c callMsg) (string, []byte, *wireErr) {
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			pg.mu.Lock()
			n := len(pg.fileBytes)
			pg.mu.Unlock()
			if n == len(good) {
				break
			}
		}
		return `{"installed":true}`, nil, nil
	})
	sum := sha256.Sum256(good)
	sha := hex.EncodeToString(sum[:])
	args, _ := json.Marshal(map[string]string{"path": goodPath})
	data, _, err := ph.Call(context.Background(), "install_app", args, nil)
	if err != nil || string(data) != `{"installed":true}` {
		t.Fatalf("%s %+v", data, err)
	}
	pg.mu.Lock()
	if len(pg.calls) != 1 || pg.calls[0].Tool != "install_app" {
		t.Fatalf("calls %+v", pg.calls)
	}
	jsonEqual(t, "the call's args", pg.calls[0].Args, `{"name":"shop.apk","size":`+strconv.Itoa(len(good))+`,"sha256":"`+sha+`"}`)
	if want := (fileHead{"file", pg.calls[0].Call, "shop.apk", int64(len(good)), sha}); len(pg.heads) != 1 || pg.heads[0] != want {
		t.Errorf("heads %+v, want %+v", pg.heads, want)
	}
	if !bytes.Equal(pg.fileBytes, good) {
		t.Errorf("%d bytes arrived of %d", len(pg.fileBytes), len(good))
	}
	pg.fileBytes = nil
	pg.mu.Unlock()

	// The agent's step goes on the wire beside the file's name, size and hash.
	args, _ = json.Marshal(map[string]string{"path": goodPath, "step": "Install the shop app"})
	data, _, err = ph.Call(context.Background(), "install_app", args, nil)
	if err != nil || string(data) != `{"installed":true}` {
		t.Fatalf("with a step: %s %+v", data, err)
	}
	pg.mu.Lock()
	defer pg.mu.Unlock()
	if len(pg.calls) != 2 {
		t.Fatalf("calls %+v", pg.calls)
	}
	jsonEqual(t, "the call's args with a step", pg.calls[1].Args, `{"name":"shop.apk","size":`+strconv.Itoa(len(good))+`,"sha256":"`+sha+`","step":"Install the shop app"}`)
}

// A file the link cannot send within the call: the call's answer says how much went and that the link is too slow,
// before the call's limit.
func TestFileTooBigForTheCall(t *testing.T) {
	rm := newTestRoom(t)
	pg := newTestPage(t, rm, testSecret)
	pg.autoAccept = true
	l := testLink(rm)
	_, ph := connectReady(t, l, pg)
	gate := make(chan struct{})
	pg.mu.Lock()
	pg.fileGate = gate
	pg.mu.Unlock()
	t.Cleanup(func() { close(gate) })
	// The page answers once the file is there, which it never is within the call.
	pg.setAnswer(func(c callMsg) (string, []byte, *wireErr) {
		<-gate
		return `{"installed":true}`, nil, nil
	})
	pkg := append([]byte("PK\x03\x04"), make([]byte, 12<<20)...)
	path := filepath.Join(t.TempDir(), "big.apk")
	if err := os.WriteFile(path, pkg, 0o600); err != nil {
		t.Fatal(err)
	}
	args, _ := json.Marshal(map[string]string{"path": path})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, _, err := ph.Call(ctx, "install_app", args, nil)
	if code(err) != "timeout" || !regexp.MustCompile(`^the file did not finish sending within the call \(\d+(\.\d)? of 12\.6 MB sent\): this link is too slow for a file this big$`).MatchString(err.Text) {
		t.Fatalf("%+v", err)
	}
	if ctx.Err() != nil {
		t.Errorf("answered at the call's limit, not before it")
	}
}

// sendFile keeps its parts to 64 KiB and waits while the channel holds more than 4 MiB.
func TestFileSendWaitsAboveFourMiB(t *testing.T) {
	dir := t.TempDir()
	b := append([]byte("PK\x03\x04"), bytes.Repeat([]byte{7}, 2*partMax)...)
	path := filepath.Join(dir, "a.apk")
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	p, aerr := openPackage(path)
	if aerr != nil {
		t.Fatal(aerr)
	}
	defer p.Close()
	ch := &fakeChannel{}
	ch.set(fileHigh + 1)
	done := make(chan error, 1)
	go func() { done <- sendFile(context.Background(), ch, 3, p) }()
	time.Sleep(150 * time.Millisecond)
	if n := ch.count(); n != 1 {
		t.Fatalf("%d messages while the channel is full, want the head alone", n)
	}
	ch.set(fileLow)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	ch.mu.Lock()
	defer ch.mu.Unlock()
	if len(ch.sent) != 4 || len(ch.sent[1]) != partMax || len(ch.sent[3]) != 4 || ch.threshold != fileLow {
		t.Errorf("%d messages, threshold %d", len(ch.sent), ch.threshold)
	}
}

// fakeChannel is a data channel whose buffered amount the test sets; coming down to the threshold fires the low event,
// as pion's does.
type fakeChannel struct {
	mu        sync.Mutex
	buffered  uint64
	threshold uint64
	low       func()
	sent      [][]byte
}

func (f *fakeChannel) Send(b []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, bytes.Clone(b))
	return nil
}

func (f *fakeChannel) SendText(s string) error { return f.Send([]byte(s)) }

func (f *fakeChannel) BufferedAmount() uint64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.buffered
}

func (f *fakeChannel) SetBufferedAmountLowThreshold(n uint64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.threshold = n
}

func (f *fakeChannel) OnBufferedAmountLow(fn func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.low = fn
}

func (f *fakeChannel) set(n uint64) {
	f.mu.Lock()
	was, th, fn := f.buffered, f.threshold, f.low
	f.buffered = n
	f.mu.Unlock()
	if was > th && n <= th && fn != nil {
		fn()
	}
}

func (f *fakeChannel) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.sent)
}
