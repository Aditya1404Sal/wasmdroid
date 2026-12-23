// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

// pion/webrtc for the agent's program: one ECDSA P-256 certificate per program run, in memory only; the room's ICE
// servers; pion's default mDNS (query only: it resolves Chrome's .local names); pion's logging off, so no address
// reaches stderr. The relay's own mode never builds any of it. And the SDP rules the page keeps (share-signal.ts).

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"math"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/pion/logging"
	"github.com/pion/webrtc/v4"
)

// pionAPIs counts the pion APIs this run built.
var pionAPIs atomic.Int32

// peerKit is this program run's certificate and pion API, made at the first link.
type peerKit struct {
	once sync.Once
	cert webrtc.Certificate
	fp   string
	api  *webrtc.API
	err  error
}

// get makes the kit once; tune changes pion's settings (tests keep pion on loopback).
func (k *peerKit) get(tune func(*webrtc.SettingEngine)) (*peerKit, error) {
	k.once.Do(func() {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			k.err = err
			return
		}
		cert, err := webrtc.GenerateCertificate(key)
		if err != nil {
			k.err = err
			return
		}
		fps, err := cert.GetFingerprints()
		if err != nil {
			k.err = err
			return
		}
		for _, f := range fps {
			if f.Algorithm == "sha-256" {
				k.fp = normFp(f.Value)
			}
		}
		var se webrtc.SettingEngine
		se.LoggerFactory = quietLogs{}
		if tune != nil {
			tune(&se)
		}
		k.cert = *cert
		k.api = webrtc.NewAPI(webrtc.WithSettingEngine(se))
		pionAPIs.Add(1)
	})
	return k, k.err
}

// quietLogs gives pion loggers that write nothing.
type quietLogs struct{}

func (quietLogs) NewLogger(string) logging.LeveledLogger { return quiet{} }

type quiet struct{}

func (quiet) Trace(string)          {}
func (quiet) Tracef(string, ...any) {}
func (quiet) Debug(string)          {}
func (quiet) Debugf(string, ...any) {}
func (quiet) Info(string)           {}
func (quiet) Infof(string, ...any)  {}
func (quiet) Warn(string)           {}
func (quiet) Warnf(string, ...any)  {}
func (quiet) Error(string)          {}
func (quiet) Errorf(string, ...any) {}

// iceServers are the room's servers in pion's form.
func iceServers(list []iceServer) []webrtc.ICEServer {
	out := make([]webrtc.ICEServer, 0, len(list))
	for _, s := range list {
		srv := webrtc.ICEServer{URLs: s.URLs, Username: s.Username}
		if s.Credential != "" {
			srv.Credential = s.Credential
		}
		out = append(out, srv)
	}
	return out
}

var sdpLines = regexp.MustCompile(`\r\n|\r|\n`)

// splitSDP splits an SDP into its lines and the ending after each ("" after the last).
func splitSDP(sdp string) (lines, ends []string) {
	at := 0
	for _, m := range sdpLines.FindAllStringIndex(sdp, -1) {
		lines = append(lines, sdp[at:m[0]])
		ends = append(ends, sdp[m[0]:m[1]])
		at = m[1]
	}
	return append(lines, sdp[at:]), append(ends, "")
}

var mPort = regexp.MustCompile(`^(m=\S+ )(\d+)`)

// sdpWithoutAddresses is the SDP with no network address: no candidate or end-of-candidates line, every c= line
// c=IN IP4 0.0.0.0 and every m= line's port 9 (a port of 0 stays 0). Each line keeps its ending.
func sdpWithoutAddresses(sdp string) string {
	lines, ends := splitSDP(sdp)
	var b strings.Builder
	for i, l := range lines {
		switch {
		case strings.HasPrefix(l, "a=candidate"), strings.HasPrefix(l, "a=end-of-candidates"):
			continue
		case strings.HasPrefix(l, "c="):
			l = "c=IN IP4 0.0.0.0"
		case strings.HasPrefix(l, "m="):
			if m := mPort.FindStringSubmatch(l); m != nil && strings.Trim(m[2], "0") != "" {
				l = m[1] + "9" + l[len(m[0]):]
			}
		}
		b.WriteString(l + ends[i])
	}
	return b.String()
}

// sdpRefusal is "" for an SDP without network addresses (the room's rule), else why not.
func sdpRefusal(sdp string) string {
	lines, _ := splitSDP(sdp)
	for _, l := range lines {
		if strings.HasPrefix(l, "a=candidate") {
			return "a candidate line"
		}
		if strings.HasPrefix(l, "c=") && l != "c=IN IP4 0.0.0.0" && l != "c=IN IP6 ::" {
			return "a network address"
		}
	}
	return ""
}

var fpLine = regexp.MustCompile(`^(\S+)[ \t]+(\S+)[ \t]*$`)

// sdpFingerprint is the SDP's certificate fingerprint when every a=fingerprint: line is sha-256 with one same value;
// "" for none, another hash or two values.
func sdpFingerprint(sdp string) string {
	fp := ""
	lines, _ := splitSDP(sdp)
	for _, l := range lines {
		if !strings.HasPrefix(strings.ToLower(l), "a=fingerprint:") {
			continue
		}
		m := fpLine.FindStringSubmatch(l[len("a=fingerprint:"):])
		if m == nil || strings.ToLower(m[1]) != "sha-256" {
			return ""
		}
		v := normFp(m[2])
		if !fpRe.MatchString(v) || (fp != "" && v != fp) {
			return ""
		}
		fp = v
	}
	return fp
}

// candOf is a remote candidate from the room, rebuilt from its own fields; ok false for anything else.
func candOf(raw json.RawMessage) (webrtc.ICECandidateInit, bool) {
	c, err := objOf(raw)
	if err != nil {
		return webrtc.ICECandidateInit{}, false
	}
	cand, err := c.str("candidate")
	if err != nil {
		return webrtc.ICECandidateInit{}, false
	}
	init := webrtc.ICECandidateInit{Candidate: cand}
	if mid, err := c.str("sdpMid"); err == nil {
		init.SDPMid = &mid
	}
	if i, err := c.num("sdpMLineIndex", 0, math.MaxUint16); err == nil {
		idx := uint16(i)
		init.SDPMLineIndex = &idx
	}
	if u, err := c.str("usernameFragment"); err == nil {
		init.UsernameFragment = &u
	}
	return init, true
}

// candJSON is a local candidate as the page's RTCIceCandidate.toJSON().
func candJSON(c *webrtc.ICECandidate) map[string]any {
	j := c.ToJSON()
	m := map[string]any{"candidate": j.Candidate}
	if j.SDPMid != nil {
		m["sdpMid"] = *j.SDPMid
	}
	if j.SDPMLineIndex != nil {
		m["sdpMLineIndex"] = *j.SDPMLineIndex
	}
	if j.UsernameFragment != nil {
		m["usernameFragment"] = *j.UsernameFragment
	}
	return m
}
