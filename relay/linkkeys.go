// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

// An AI link's secret and what the program derives from it, as the page does (share-key.ts under LINK_NAMES): the room
// id, the MAC key (the hellos, the commitment, each SDP, an answer bound to its offer) and the check words' key.

import (
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
)

// keyNames are the HKDF infos of the room id, the MAC key and the words key.
type keyNames struct{ Room, Mac, Words string }

// linkNames are an AI link's; a share's secret and a link's never give the same keys.
var linkNames = keyNames{Room: "wasmdroid ai room 1", Mac: "wasmdroid ai mac 1", Words: "wasmdroid ai words 1"}

// keys: the room id (32 hex digits) and the two HMAC keys.
type keys struct {
	room       string
	mac, words []byte
}

var (
	secretRe = regexp.MustCompile(`^[A-Za-z0-9_-]{22}$`)
	fpRe     = regexp.MustCompile(`^([0-9A-F]{2}:){31}[0-9A-F]{2}$`)
	macRe    = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
)

var b64u = base64.RawURLEncoding

// deriveKeys is HKDF-SHA-256 over the secret's 16 bytes, salt empty: n.Room gives the room id, n.Mac and n.Words the
// two 32-byte HMAC keys.
func deriveKeys(secret string, n keyNames) (keys, error) {
	raw, err := b64u.DecodeString(secret)
	if !secretRe.MatchString(secret) || err != nil || len(raw) != 16 {
		return keys{}, errors.New("a link secret is 22 base64url characters")
	}
	room, err := hkdf.Key(sha256.New, raw, nil, n.Room, 16)
	if err != nil {
		return keys{}, err
	}
	mac, err := hkdf.Key(sha256.New, raw, nil, n.Mac, 32)
	if err != nil {
		return keys{}, err
	}
	words, err := hkdf.Key(sha256.New, raw, nil, n.Words, 32)
	if err != nil {
		return keys{}, err
	}
	return keys{room: hex.EncodeToString(room), mac: mac, words: words}, nil
}

// newSecret is a new link secret: 16 random bytes, base64url without padding.
func newSecret() string {
	b := make([]byte, 16)
	rand.Read(b)
	return b64u.EncodeToString(b)
}

func hmacOf(key []byte, text string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(text))
	return h.Sum(nil)
}

func (k keys) sign(text string) string { return b64u.EncodeToString(hmacOf(k.mac, text)) }

// verify: mac is sign's for text, compared in constant time; false for a mac that is not 43 base64url characters.
func (k keys) verify(text, mac string) bool {
	if !macRe.MatchString(mac) {
		return false
	}
	got, err := b64u.DecodeString(mac)
	return err == nil && hmac.Equal(got, hmacOf(k.mac, text))
}

// fpMac is a hello's MAC of a side's fingerprint ("send" is the page, "get" the program).
func (k keys) fpMac(side, fp string) string { return k.sign(side + "\n" + fp) }

// helloMac is the program's hello: its fingerprint and its client's name under one MAC.
func (k keys) helloMac(side, fp, who string) string { return k.sign(side + "\n" + fp + "\n" + who) }

// commitOf is the commitment to a fingerprint.
func (k keys) commitOf(fp string) string { return k.sign("commit\n" + fp) }

// sdpText is what an SDP's MAC covers; an answer's also names the offer it answers by its SHA-256.
func sdpText(kind, sdp, offer string) string {
	if kind == "offer" {
		return "sdp\noffer\n" + sdp
	}
	d := sha256.Sum256([]byte(offer))
	return "sdp\nanswer\n" + b64u.EncodeToString(d[:]) + "\n" + sdp
}

func (k keys) sdpMac(kind, sdp, offer string) string { return k.sign(sdpText(kind, sdp, offer)) }

// checkWords are the two words both sides show: checkWordList at bytes 0 and 1 of the words key's HMAC of the page's
// and the program's fingerprints.
func (k keys) checkWords(pageFp, agentFp string) [2]string {
	h := hmacOf(k.words, pageFp+"\n"+agentFp)
	return [2]string{checkWordList[h[0]], checkWordList[h[1]]}
}

// normFp is a fingerprint as fpRe and the MACs take it: trimmed, upper case.
func normFp(fp string) string { return strings.ToUpper(strings.TrimSpace(fp)) }

// parseLink takes only a link of the program's own site: <origin>/ai#ai=<22 base64url characters>; it gives the secret.
func parseLink(origin, link string) (string, *AgentErr) {
	rest, ok := strings.CutPrefix(link, origin+"/ai#ai=")
	if !ok || !secretRe.MatchString(rest) {
		return "", agentErr("link_bad", "this is not a wasmdroid AI link of %s: ask your user for the link from the phone's AI panel (it ends in /ai#ai= and 22 characters)", origin)
	}
	if raw, err := b64u.DecodeString(rest); err != nil || len(raw) != 16 {
		return "", agentErr("link_bad", "the link's secret is cut or changed: ask your user for the link from the phone's AI panel")
	}
	return rest, nil
}
