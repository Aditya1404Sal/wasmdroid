// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// wireFixture is testdata/agent-wire.json, the page's agent-wire.ts verdicts on each message.
type wireFixture struct {
	Limits map[string]int64
	Rules  struct {
		PhoneName string `json:"phoneName"`
		SHA256    string `json:"sha256"`
	}
	Enums struct {
		Tools      []string `json:"tools"`
		Codes      []string `json:"codes"`
		ListStates []string `json:"listStates"`
		ByeWhys    []string `json:"byeWhys"`
		Android    []string `json:"android"`
	}
	FromProgram []wireRow `json:"fromProgram"`
	FromPage    []wireRow `json:"fromPage"`
	FileHead    []wireRow `json:"fileHead"`
	Long        []struct {
		Dir, Note, Head, Fill, Tail string
		Count, Bytes                int
		OK, Refused                 bool
	} `json:"long"`
	Who []struct {
		Name json.RawMessage `json:"name"`
		Who  *string         `json:"who"`
	} `json:"who"`
	Errors []wireRow `json:"errors"`
}

type wireRow struct {
	Note    string          `json:"note"`
	Text    string          `json:"text"`
	OK      json.RawMessage `json:"ok"`
	Refused bool            `json:"refused"`
}

func readWire(t *testing.T) wireFixture {
	t.Helper()
	b, err := os.ReadFile("testdata/agent-wire.json")
	if err != nil {
		t.Fatal(err)
	}
	var f wireFixture
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

var decoders = map[string]func([]byte) (any, error){
	"fromProgram": decodeFromProgram,
	"fromPage":    decodeFromPage,
	"fileHead":    func(b []byte) (any, error) { return decodeFileHead(b) },
}

// sameJSON: a and b hold the same JSON value.
func sameJSON(t *testing.T, a, b []byte) bool {
	t.Helper()
	var x, y any
	if err := json.Unmarshal(a, &x); err != nil {
		t.Fatalf("%s: %v", a, err)
	}
	if err := json.Unmarshal(b, &y); err != nil {
		t.Fatalf("%s: %v", b, err)
	}
	return reflect.DeepEqual(x, y)
}

// Every fixture message of both directions and every file head decodes to its rebuilt form or is refused, as the page
// says; the sizes count UTF-8 bytes; the limits and the lists are the page's.
func TestWireMessagesAsTheFixture(t *testing.T) {
	f := readWire(t)
	limits := map[string]int64{"WIRE_V": wireV, "CTL_MAX": ctlMax, "PART_MAX": partMax, "MESSAGE_MIN": messageMin, "TICK_MS": tickMs,
		"WHO_MAX": whoMax, "FILE_MAX": fileMax, "FILE_NAME_MAX": fileNameMax}
	if !reflect.DeepEqual(f.Limits, limits) {
		t.Errorf("limits %v, the page's %v", limits, f.Limits)
	}
	if phoneNameRe.String() != f.Rules.PhoneName || sha256Re.String() != f.Rules.SHA256 {
		t.Errorf("rules %q %q", phoneNameRe, sha256Re)
	}
	for _, c := range []struct {
		name      string
		mine, its []string
	}{{"tools", agentTools, f.Enums.Tools}, {"codes", agentCodes, f.Enums.Codes}, {"states", listStates, f.Enums.ListStates},
		{"byes", byeWhys, f.Enums.ByeWhys}, {"android", androids, f.Enums.Android}} {
		if !slices.Equal(c.mine, c.its) {
			t.Errorf("%s %q, the page's %q", c.name, c.mine, c.its)
		}
	}
	n := 0
	for dir, rows := range map[string][]wireRow{"fromProgram": f.FromProgram, "fromPage": append(f.FromPage, f.Errors...), "fileHead": f.FileHead} {
		for _, r := range rows {
			n++
			got, err := decoders[dir]([]byte(r.Text))
			switch {
			case r.Refused && err == nil:
				t.Errorf("%s %q: taken as %+v", dir, r.Note, got)
			case r.Refused:
				if _, ok := err.(errWire); !ok {
					t.Errorf("%s %q: %T", dir, r.Note, err)
				}
			case err != nil:
				t.Errorf("%s %q: %v", dir, r.Note, err)
			case !sameJSON(t, encodeWire(got), r.OK):
				t.Errorf("%s %q: %s, the page's %s", dir, r.Note, encodeWire(got), r.OK)
			}
		}
	}
	if n < 200 {
		t.Errorf("only %d rows", n)
	}
	for _, r := range f.Long {
		text := r.Head + strings.Repeat(r.Fill, r.Count) + r.Tail
		if len(text) != r.Bytes {
			t.Errorf("%q: %d bytes, the fixture's %d", r.Note, len(text), r.Bytes)
		}
		if _, err := decoders[r.Dir]([]byte(text)); (err == nil) != r.OK {
			t.Errorf("%s %q: %v", r.Dir, r.Note, err)
		}
	}
	// What this program sends, the page's reader takes back as sent.
	for _, m := range []any{helloMsg{"hello", wireV}, callMsg{"call", 1, "tap", json.RawMessage(`{"target":{"ref":"e1"}}`)},
		cancelMsg{"cancel", 1}, closeMsg{"close", true}, bareMsg{"tick"}, bareMsg{"net-closed"}, numMsg{"pong", 3}, byeMsg{"bye", "left"}} {
		back, err := decodeFromProgram(encodeWire(m))
		if err != nil || !reflect.DeepEqual(back, m) {
			t.Errorf("%+v came back %+v %v", m, back, err)
		}
	}
	h := fileHead{"file", 3, "app.apk", 1, strings.Repeat("0", 64)}
	if back, err := decodeFileHead(encodeWire(h)); err != nil || back != h {
		t.Errorf("file head %+v %v", back, err)
	}
	if got := string(encodeWire(callMsg{"call", 1, "type", json.RawMessage(`{"text":"<a&b>"}`)})); got != `{"t":"call","call":1,"tool":"type","args":{"text":"<a&b>"}}` {
		t.Errorf("escaped %s", got)
	}
}

// The fixture's who rows count runes and lose control and bidi characters; every AgentCode has one error result.
func TestWireWhoAndErrorRows(t *testing.T) {
	f := readWire(t)
	if len(f.Who) < 20 {
		t.Fatalf("%d who rows", len(f.Who))
	}
	for _, r := range f.Who {
		var name string
		if json.Unmarshal(r.Name, &name) != nil || r.Name[0] != '"' {
			name = "" // the program reads a name that is no text as none
		}
		want := ""
		if r.Who != nil {
			want = *r.Who
		}
		if got := whoOf(name); got != want {
			t.Errorf("whoOf(%s) = %q, the page's %q", r.Name, got, want)
		}
	}
	codes := map[string]int{}
	for _, r := range f.Errors {
		got, err := decodeFromPage([]byte(r.Text))
		res, ok := got.(resultMsg)
		if err != nil || !ok || res.OK || res.Error == nil {
			t.Fatalf("%q: %+v %v", r.Note, got, err)
		}
		codes[res.Error.Code]++
	}
	for _, c := range agentCodes {
		if codes[c] != 1 {
			t.Errorf("%s: %d error results", c, codes[c])
		}
	}
	if len(codes) != len(agentCodes) {
		t.Errorf("codes %v", codes)
	}
	// Every code this program answers with is one of them.
	for _, c := range []string{"link_bad", "link_ended", "link_lost", "refused", "no_path", "site_unreachable", "program_old", "phone_busy", "file_refused", "timeout"} {
		if !slices.Contains(agentCodes, c) {
			t.Errorf("%s is no AgentCode", c)
		}
	}
}
