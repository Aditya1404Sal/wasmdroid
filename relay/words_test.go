// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

import (
	"regexp"
	"testing"
)

// The 256 check words are distinct and plain to say: lowercase letters only (TestLinkKeysVector holds them to the
// page's list).
func TestCheckWordList(t *testing.T) {
	plain := regexp.MustCompile(`^[a-z]{2,12}$`)
	seen := map[string]bool{}
	for i, w := range checkWordList {
		if !plain.MatchString(w) || seen[w] {
			t.Errorf("word %d: %q", i, w)
		}
		seen[w] = true
	}
}
