// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

// The OS's command that opens a URL in a browser tab: exec with fixed arguments, never a shell.

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
	"unicode"
)

// openArgv is the command that opens url. browser is WASMDROID_BROWSER: on macOS an app name for `open -a`, on every
// system a path with a / that is a program (run with the URL as its one argument: `open -a` names no profile).
func openArgv(goos, browser, url string) ([]string, error) {
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") || strings.ContainsFunc(url, unicode.IsControl) {
		return nil, errors.New("the URL is not an http(s) address on one line")
	}
	if strings.HasPrefix(browser, "-") || strings.ContainsFunc(browser, unicode.IsControl) {
		return nil, errors.New("WASMDROID_BROWSER is not a browser's name or path")
	}
	if browser != "" && strings.ContainsAny(browser, `/\`) {
		if fi, err := os.Stat(browser); goos != "darwin" || (err == nil && fi.Mode().IsRegular() && fi.Mode().Perm()&0o111 != 0) {
			return []string{browser, url}, nil
		}
	}
	switch goos {
	case "darwin":
		if browser != "" {
			return []string{"/usr/bin/open", "-a", browser, url}, nil
		}
		return []string{"/usr/bin/open", url}, nil
	case "linux", "windows":
		if browser != "" {
			return []string{browser, url}, nil
		}
		if goos == "linux" {
			return []string{"xdg-open", url}, nil
		}
		return []string{"rundll32.exe", "url.dll,FileProtocolHandler", url}, nil
	}
	return nil, fmt.Errorf("no way to open a browser on %s", goos)
}

// runOpen starts argv. A command that fails within a moment is an error; one still running (a browser) is a start.
func runOpen(argv []string) error {
	cmd := exec.Command(argv[0], argv[1:]...)
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(3 * time.Second):
		return nil
	}
}
