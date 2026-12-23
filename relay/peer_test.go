// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

// The relay's own mode, and mcp until a connect_phone, build no pion; the first link makes the run's one certificate.
func TestRelayModeStartsNoPion(t *testing.T) {
	before := pionAPIs.Load()
	srv := relayServer(t, loopbackOnly)
	port := tcpServer(t, func(c net.Conn) {
		defer c.Close()
		c.Write([]byte("hi"))
	})
	cl := dial(t, srv)
	cl.connect(streamTCP, 1, "127.0.0.1", port)
	if p := cl.await(pktData, 1); string(p.payload) != "hi" {
		t.Fatalf("got %q", p.payload)
	}
	s := newMCPServer(mcpConfig{"http://127.0.0.1:1", 6001})
	c := newClient(t, s)
	c.initialize("2025-06-18", "Test Agent")
	c.tool(1, "list_phones", map[string]any{})
	if n := pionAPIs.Load() - before; n != 0 || s.Link.(*Link).kit.api != nil {
		t.Fatalf("%d pion APIs before any link", n)
	}

	// Two links to a site that does not answer: one certificate and one API for the run.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	origin := "http://" + ln.Addr().String()
	ln.Close()
	l := &Link{Origin: origin, tune: loopbackPion, times: fastTimes}
	var fps []string
	for range 2 {
		if _, _, err := l.Connect(context.Background(), origin+"/ai#ai="+testSecret, "a", time.Second, nil); err == nil || err.Code != "site_unreachable" {
			t.Fatalf("%+v", err)
		}
		fps = append(fps, l.kit.fp)
	}
	if n := pionAPIs.Load() - before; n != 1 || fps[0] != fps[1] || !fpRe.MatchString(fps[0]) {
		t.Errorf("%d pion APIs, fingerprints %d and %d characters", n, len(fps[0]), len(fps[1]))
	}
	if _, fp := l.Make(); fp != fps[0] {
		t.Errorf("Make gave another certificate")
	}
}

// The SDP rules the page keeps: no address in what goes through the room, one sha-256 fingerprint.
func TestSDPRules(t *testing.T) {
	sdp := strings.Join([]string{"v=0", "o=- 1 2 IN IP4 127.0.0.1", "s=-", "c=IN IP4 192.0.2.7", "m=application 54321 UDP/DTLS/SCTP webrtc-datachannel",
		"a=candidate:1 1 udp 2113937151 192.0.2.7 54321 typ host", "a=end-of-candidates", "m=audio 0 RTP/AVP 0",
		"a=fingerprint:sha-256 AB:CD", ""}, "\r\n")
	clean := sdpWithoutAddresses(sdp)
	want := strings.Join([]string{"v=0", "o=- 1 2 IN IP4 127.0.0.1", "s=-", "c=IN IP4 0.0.0.0", "m=application 9 UDP/DTLS/SCTP webrtc-datachannel",
		"m=audio 0 RTP/AVP 0", "a=fingerprint:sha-256 AB:CD", ""}, "\r\n")
	if clean != want {
		t.Errorf("without addresses %q", clean)
	}
	if why := sdpRefusal(sdp); why == "" {
		t.Error("an SDP with a candidate passed")
	}
	if why := sdpRefusal(clean); why != "" {
		t.Errorf("the clean SDP: %s", why)
	}
	fp := strings.Repeat("AB:", 31) + "AB"
	for in, want := range map[string]string{
		"a=fingerprint:sha-256 " + fp:                                     normFp(fp),
		"a=fingerprint:sha-256 " + fp + "\r\na=fingerprint:SHA-256 " + fp: normFp(fp),
		"a=fingerprint:sha-1 " + fp:                                       "",
		"a=fingerprint:sha-256 " + fp + "\r\na=fingerprint:sha-256 " + strings.Repeat("CD:", 31) + "CD": "",
		"a=fingerprint:sha-256 AB:CD": "",
		"v=0":                         "",
	} {
		if got := sdpFingerprint(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
