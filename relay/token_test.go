// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func names(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
}

func TestTokenDir(t *testing.T) {
	t.Setenv("WASMDROID_RELAY_DIR", "/some/where")
	if got := tokenDir(); got != "/some/where" {
		t.Errorf("tokenDir %q", got)
	}
	home := t.TempDir()
	t.Setenv("WASMDROID_RELAY_DIR", "")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if got := tokenDir(); got != filepath.Join(home, ".wasmdroid-relay") {
		t.Errorf("tokenDir %q", got)
	}
}

// The token file: 32 random bytes in hex, mode 0600, written whole; a stale one is replaced; each port has its own.
func TestTokenFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "relay")
	hex64 := regexp.MustCompile(`^[0-9a-f]{64}$`)
	file := filepath.Join(dir, "agent-6001.token")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("a stale token"), 0o644); err != nil {
		t.Fatal(err)
	}
	tok, remove, err := writeToken(dir, 6001)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(file)
	if string(b) != tok || !hex64.MatchString(tok) {
		t.Errorf("file %q, token %q", b, tok)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(file); fi.Mode().Perm() != 0o600 {
			t.Errorf("mode %v", fi.Mode().Perm())
		}
	}
	tok2, remove2, err := writeToken(dir, 6002)
	if err != nil || tok2 == tok {
		t.Fatalf("a second port's token %q %v", tok2, err)
	}
	if got := names(t, dir); !slices.Equal(got, []string{"agent-6001.token", "agent-6002.token"}) {
		t.Errorf("files %q", got)
	}
	if b, _ := os.ReadFile(file); string(b) != tok {
		t.Errorf("the first token changed")
	}
	remove()
	remove()
	if got := names(t, dir); !slices.Equal(got, []string{"agent-6002.token"}) {
		t.Errorf("after the first's removal: %q", got)
	}
	remove2()
	if got := names(t, dir); len(got) != 0 {
		t.Errorf("after both: %q", got)
	}
	// A new run makes a new token.
	tok3, remove3, err := writeToken(dir, 6001)
	if err != nil || tok3 == tok {
		t.Errorf("a new run's token %q %v", tok3, err)
	}
	remove3()
}

// The relay program makes its token at its start and removes it before it exits, on Ctrl+C too.
func TestTokenFileIsGoneAtExit(t *testing.T) {
	dir := t.TempDir()
	port := freeTCPPort(t)
	file := filepath.Join(dir, "agent-"+strconv.Itoa(port)+".token")
	cmd, out := startRelayProgram(t, "-port "+strconv.Itoa(port)+" -adb-port 15591", "WASMDROID_RELAY_DIR="+dir)
	for deadline := time.Now().Add(10 * time.Second); !strings.Contains(out.String(), "Your relay runs on this computer."); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			cmd.Process.Kill()
			t.Fatalf("the relay printed %q", out.String())
		}
	}
	if fi, err := os.Stat(file); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) {
		t.Fatalf("the token file while it runs: %v", err)
	}
	cmd.Process.Signal(syscall.SIGTERM)
	cmd.Wait()
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("the token file after exit: %v", err)
	}
	if got := names(t, dir); len(got) != 0 {
		t.Errorf("files after exit %q", got)
	}
}
