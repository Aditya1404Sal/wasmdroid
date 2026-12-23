// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// linkVector is testdata/agent-link-vector.json, the page's share-key.ts results for one made-up link secret.
type linkVector struct {
	Names                              struct{ Room, Mac, Words string }
	Secret, PageFp, AgentFp, Who, Room string
	PageHello, AgentHello, Commit      struct{ Text, Mac string }
	Offer, Answer                      struct{ SDP, Text, Mac string }
	Words                              struct {
		Text string
		Pair [2]string
	}
	CheckWords []string
}

func readVector(t *testing.T) linkVector {
	t.Helper()
	b, err := os.ReadFile("testdata/agent-link-vector.json")
	if err != nil {
		t.Fatal(err)
	}
	var v linkVector
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// The page's keys, MACs and words for the vector's secret, and its 256 words.
func TestLinkKeysVector(t *testing.T) {
	v := readVector(t)
	if (keyNames{v.Names.Room, v.Names.Mac, v.Names.Words}) != linkNames {
		t.Fatalf("names %+v", v.Names)
	}
	if len(v.CheckWords) != 256 {
		t.Fatalf("%d words", len(v.CheckWords))
	}
	for i, w := range v.CheckWords {
		if checkWordList[i] != w {
			t.Errorf("word %d: %q, the page's %q", i, checkWordList[i], w)
		}
	}
	k, err := deriveKeys(v.Secret, linkNames)
	if err != nil {
		t.Fatal(err)
	}
	if k.room != v.Room {
		t.Errorf("room %s, want %s", k.room, v.Room)
	}
	for _, c := range []struct{ name, got, want string }{
		{"page hello", k.fpMac("send", v.PageFp), v.PageHello.Mac},
		{"agent hello", k.helloMac("get", v.AgentFp, v.Who), v.AgentHello.Mac},
		{"commit", k.commitOf(v.AgentFp), v.Commit.Mac},
		{"offer", k.sdpMac("offer", v.Offer.SDP, ""), v.Offer.Mac},
		{"answer", k.sdpMac("answer", v.Answer.SDP, v.Offer.SDP), v.Answer.Mac},
		{"offer's text", sdpText("offer", v.Offer.SDP, ""), v.Offer.Text},
		{"answer's text", sdpText("answer", v.Answer.SDP, v.Offer.SDP), v.Answer.Text},
	} {
		if c.got != c.want {
			t.Errorf("%s: %q, want %q", c.name, c.got, c.want)
		}
	}
	if !k.verify(v.AgentHello.Text, v.AgentHello.Mac) || k.verify(v.AgentHello.Text, v.PageHello.Mac) || k.verify(v.AgentHello.Text, "x") {
		t.Error("verify")
	}
	if got := k.checkWords(v.PageFp, v.AgentFp); got != v.Words.Pair {
		t.Errorf("words %v, want %v", got, v.Words.Pair)
	}
	// The same secret under a share's names gives another room.
	share, err := deriveKeys(v.Secret, keyNames{"wasmdroid share room 1", "wasmdroid share mac 1", "wasmdroid share words 1"})
	if err != nil || share.room == k.room || share.fpMac("send", v.PageFp) == v.PageHello.Mac {
		t.Errorf("a share's keys %v %v", share.room, err)
	}
	// The fingerprints in the SDPs, and no address.
	if fp := sdpFingerprint(v.Offer.SDP); fp != v.PageFp {
		t.Errorf("offer fingerprint %q", fp)
	}
	if fp := sdpFingerprint(v.Answer.SDP); fp != v.AgentFp {
		t.Errorf("answer fingerprint %q", fp)
	}
	for _, sdp := range []string{v.Offer.SDP, v.Answer.SDP} {
		if sdpRefusal(sdp) != "" || sdpWithoutAddresses(sdp) != sdp {
			t.Errorf("an address in %q", sdp)
		}
	}
	for _, bad := range []string{"", "x", strings.Repeat("A", 21), strings.Repeat("A", 23), strings.Repeat("A", 21) + "="} {
		if _, err := deriveKeys(bad, linkNames); err == nil {
			t.Errorf("secret %q taken", bad)
		}
	}
	if s := newSecret(); !secretRe.MatchString(s) || s == newSecret() {
		t.Errorf("newSecret %q", s)
	}
}

// Only <origin>/ai#ai=<22 base64url characters> of the program's own origin.
func TestParseLink(t *testing.T) {
	const s = "bWFkZS11cCBhaSBsaW5rIQ"
	for _, c := range []struct{ origin, link string }{
		{"https://wasmdroid.dev", "https://wasmdroid.dev/ai#ai=" + s},
		{"http://127.0.0.1:8505", "http://127.0.0.1:8505/ai#ai=" + s},
		{"https://test.wasmdroid.dev", "https://test.wasmdroid.dev/ai#ai=" + s},
	} {
		got, err := parseLink(c.origin, c.link)
		if err != nil || got != s {
			t.Errorf("%s: %q %v", c.link, got, err)
		}
	}
	for _, link := range []string{
		"", s, "https://wasmdroid.dev/ai#ai=", "https://evil.example/ai#ai=" + s, "http://wasmdroid.dev/ai#ai=" + s,
		"https://wasmdroid.dev.evil.example/ai#ai=" + s, "https://test.wasmdroid.dev/ai#ai=" + s, "https://wasmdroid.dev:443/ai#ai=" + s,
		"https://wasmdroid.dev/ai2#ai=" + s, "https://wasmdroid.dev/x/ai#ai=" + s, "https://wasmdroid.dev/#ai=" + s,
		"https://wasmdroid.dev/ai?x=1#ai=" + s, "https://wasmdroid.dev/ai#get=" + s, "https://wasmdroid.dev/ai#ai=" + s[:21],
		"https://wasmdroid.dev/ai#ai=" + s + "A", "https://wasmdroid.dev/ai#ai=" + s + "&x=1", "https://wasmdroid.dev/ai#ai=" + s + "#",
		"https://wasmdroid.dev/ai#ai=" + s[:21] + "+", "https://wasmdroid.dev/ai#ai=" + s[:20] + "==", " https://wasmdroid.dev/ai#ai=" + s,
		"https://wasmdroid.dev/ai#ai=" + s + "\n", "HTTPS://WASMDROID.DEV/ai#ai=" + s, "https://wasmdroid.dev/AI#ai=" + s,
	} {
		if got, err := parseLink("https://wasmdroid.dev", link); err == nil || err.Code != "link_bad" || got != "" {
			t.Errorf("%q: %q %v", link, got, err)
		} else if strings.Contains(err.Text, s) {
			t.Errorf("%q: the error names the secret", link)
		}
	}
}
