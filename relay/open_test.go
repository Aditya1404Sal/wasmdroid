// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// The OS's open command, from the design's table: the URL is always one argument, never a shell's text.
func TestOpenArgv(t *testing.T) {
	url := "https://wasmdroid.dev/?android=17&new=1&agent=1&wisp=ws://127.0.0.1:6001/#ai=abc&open=def"
	prog := filepath.Join(t.TempDir(), "my-browser.sh")
	if err := os.WriteFile(prog, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	plain := filepath.Join(t.TempDir(), "not-a-program")
	if err := os.WriteFile(plain, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		goos, browser string
		want          []string
	}{
		{"darwin", "", []string{"/usr/bin/open", url}},
		{"darwin", "Google Chrome", []string{"/usr/bin/open", "-a", "Google Chrome", url}},
		{"darwin", prog, []string{prog, url}},
		{"darwin", "/Applications/Firefox.app", []string{"/usr/bin/open", "-a", "/Applications/Firefox.app", url}},
		{"linux", "", []string{"xdg-open", url}},
		{"linux", "firefox", []string{"firefox", url}},
		{"linux", prog, []string{prog, url}},
		{"windows", "", []string{"rundll32.exe", "url.dll,FileProtocolHandler", url}},
		{"windows", `C:\Program Files\Mozilla Firefox\firefox.exe`, []string{`C:\Program Files\Mozilla Firefox\firefox.exe`, url}},
		{"windows", "firefox", []string{"firefox", url}},
	} {
		got, err := openArgv(c.goos, c.browser, url)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %q: %q %v, want %q", c.goos, c.browser, got, err, c.want)
		}
		if len(got) > 0 && got[len(got)-1] != url {
			t.Errorf("%s %q: the URL is not one last argument: %q", c.goos, c.browser, got)
		}
	}
	// A path that is no program on a system with no app names: the program is still tried (its failure is open_failed).
	if got, err := openArgv("linux", plain, url); err != nil || got[0] != plain {
		t.Errorf("a file that is no program: %q %v", got, err)
	}
	for _, c := range []struct{ goos, browser, url string }{
		{"plan9", "", url},
		{"linux", "", ""},
		{"linux", "", "file:///etc/passwd"},
		{"linux", "", "https://a.test/\n--new-window"},
		{"linux", "-evil", url},
		{"darwin", "-a", url},
	} {
		if got, err := openArgv(c.goos, c.browser, c.url); err == nil {
			t.Errorf("%s %q %q: %q", c.goos, c.browser, c.url, got)
		}
	}
}
