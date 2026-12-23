// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

// The relay's token file: what lets the agent's program, which runs as the same user, ask the relay to open a tab.

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
)

// tokenDir is WASMDROID_RELAY_DIR, else ~/.wasmdroid-relay (relay.sh's folder).
func tokenDir() string {
	if d := os.Getenv("WASMDROID_RELAY_DIR"); d != "" {
		return d
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".wasmdroid-relay")
}

func tokenFile(dir string, port int) string {
	return filepath.Join(dir, "agent-"+strconv.Itoa(port)+".token")
}

// writeToken makes this run's token (32 random bytes in hex) and writes agent-<port>.token, mode 0600, whole and in
// place of a stale one. remove deletes the file.
func writeToken(dir string, port int) (token string, remove func(), err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	return writeTokenAs(dir, port, hex.EncodeToString(b))
}

func writeTokenAs(dir string, port int, token string) (string, func(), error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", nil, err
	}
	path := tokenFile(dir, port)
	part := path + ".part"
	os.Remove(part)
	f, err := os.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", nil, err
	}
	_, err = f.WriteString(token)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(part, path)
	}
	if err != nil {
		os.Remove(part)
		return "", nil, err
	}
	return token, func() { os.Remove(path) }, nil
}
