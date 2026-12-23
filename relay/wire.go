// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

// The wire's Go half: an AI link's data channels as the page's agent-wire.ts speaks them. ctl carries one JSON text a
// message, net one Wisp packet a binary message, file install_app's head and then its bytes. Each text is read as
// JSON.parse would and rebuilt from its own fields: keys match exactly, of two same keys the last wins, a whole number
// may be written 3.0 or 2e1, and sizes count UTF-8 bytes (testdata/agent-wire.json pins both sides).

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// The wire's limits, as agent-wire.ts' (testdata/agent-wire.json's "limits").
const (
	wireV       = 1
	ctlMax      = 65536   // a program's ctl text, in bytes
	partMax     = 65536   // a binary part
	messageMin  = 65541   // a channel's max message size at least: a 64 KiB Wisp packet and its head
	tickMs      = 50      // the program's tick while a call is in flight
	whoMax      = 40      // the client's name, in characters (runes)
	fileMax     = 4 << 30 // install_app's file
	fileNameMax = 255     // its name, in UTF-8 bytes
	maxSafeInt  = 1<<53 - 1
)

// The page's tools a call may name, the error codes, list_phones' states and a bye's reasons.
var (
	agentTools = []string{"screenshot", "snapshot", "tap", "fill", "type", "press", "swipe", "scroll", "wait_for", "install_app",
		"launch_app", "stop_app", "list_apps", "open_url", "logs", "crashes", "ask_person"}
	agentCodes = []string{"link_bad", "link_ended", "link_lost", "refused", "no_path", "site_unreachable", "program_old",
		"relay_not_running", "relay_old", "no_phone", "name_taken", "not_allowed", "phone_busy", "browser_full",
		"open_failed", "tab_waiting", "paused_by_person", "stopped_by_person", "person_turn", "not_found", "ambiguous",
		"not_actionable", "stale_ref", "password_field", "bad_target", "file_refused", "install_failed", "timeout"}
	listStates = []string{"waiting", "connecting", "starting", "ready", "driving", "paused", "person_turn", "stopped", "saving", "reconnecting"}
	byeWhys    = []string{"off", "stop", "tab", "lost", "ended", "left", "old", "broken"}
	androids   = []string{"15", "16", "17"}
)

var (
	phoneNameRe = regexp.MustCompile(`^[\p{L}\p{M}\p{N} _-]{1,40}$`)
	sha256Re    = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// errWire is a message the wire refuses; the link ends as broken. Its text names a field, never a value.
type errWire struct{ why string }

func (e errWire) Error() string { return "the link sent " + e.why }

func refuse(format string, a ...any) error { return errWire{fmt.Sprintf(format, a...)} }

// obj is one JSON object as JSON.parse leaves it: each key once, the last of two same keys.
type obj map[string]json.RawMessage

// parseObj reads text (at most max bytes) as one JSON object.
func parseObj(text []byte, max int) (obj, error) {
	if len(text) > max {
		return nil, refuse("a message over %d bytes", max)
	}
	if !json.Valid(text) {
		return nil, refuse("a message that is not JSON")
	}
	return objOf(text)
}

// objOf is a valid JSON value as an object, else refused.
func objOf(raw json.RawMessage) (obj, error) {
	b := bytes.TrimLeft(raw, " \t\r\n")
	if len(b) == 0 || b[0] != '{' {
		return nil, refuse("a message that is not a JSON object")
	}
	var m obj
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, refuse("a message that is not a JSON object")
	}
	return m, nil
}

func (m obj) has(k string) bool { _, ok := m[k]; return ok }

// num is a whole number from min to max, written as JSON.parse reads it (3.0 and 2e1 are whole).
func (m obj) num(k string, min, max int64) (int64, error) {
	v := bytes.TrimSpace(m[k])
	bad := refuse("%s is not a whole number from %d to %d", k, min, max)
	// A JSON number starts with a minus or a digit; text, null and the rest are refused.
	if len(v) == 0 || (v[0] != '-' && (v[0] < '0' || v[0] > '9')) {
		return 0, bad
	}
	f, err := strconv.ParseFloat(string(v), 64)
	if err != nil || math.IsInf(f, 0) || f != math.Trunc(f) || math.Abs(f) > maxSafeInt || f < float64(min) || f > float64(max) {
		return 0, bad
	}
	return int64(f), nil
}

func (m obj) str(k string) (string, error) {
	var s string
	if v, ok := m[k]; !ok || !isString(v) || json.Unmarshal(v, &s) != nil {
		return "", refuse("%s is not text", k)
	}
	return s, nil
}

func (m obj) boolean(k string) (bool, error) {
	switch string(bytes.TrimSpace(m[k])) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	return false, refuse("%s is not true or false", k)
}

func (m obj) object(k string) (obj, error) {
	v, ok := m[k]
	if !ok {
		return nil, refuse("%s is not an object", k)
	}
	o, err := objOf(v)
	if err != nil {
		return nil, refuse("%s is not an object", k)
	}
	return o, nil
}

// raw is an object field kept whole.
func (m obj) raw(k string) (json.RawMessage, error) {
	if _, err := m.object(k); err != nil {
		return nil, err
	}
	return json.RawMessage(bytes.TrimSpace(m[k])), nil
}

func (m obj) oneOf(k string, values []string) (string, error) {
	s, err := m.str(k)
	if err != nil || !oneOf(s, values) {
		return "", refuse("%s is not one of its values", k)
	}
	return s, nil
}

// firstErr is the first refusal of a message's fields.
func firstErr(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func isString(v json.RawMessage) bool {
	b := bytes.TrimSpace(v)
	return len(b) > 0 && b[0] == '"'
}

// The messages. Each type marshals to its rebuilt form, its fields in agent-wire.ts' order.
type (
	helloMsg struct {
		T string `json:"t"`
		V int64  `json:"v"`
	}
	callMsg struct {
		T    string          `json:"t"`
		Call int64           `json:"call"`
		Tool string          `json:"tool"`
		Args json.RawMessage `json:"args"`
	}
	cancelMsg struct {
		T    string `json:"t"`
		Call int64  `json:"call"`
	}
	closeMsg struct {
		T    string `json:"t"`
		Save bool   `json:"save"`
	}
	bareMsg struct {
		T string `json:"t"`
	}
	numMsg struct {
		T string `json:"t"`
		N int64  `json:"n"`
	}
	byeMsg struct {
		T   string `json:"t"`
		Why string `json:"why"`
	}
	screenSize struct {
		W   int64 `json:"w"`
		H   int64 `json:"h"`
		DPI int64 `json:"dpi"`
	}
	phoneMsg struct {
		T       string     `json:"t"`
		V       int64      `json:"v"`
		Name    string     `json:"name"`
		Android string     `json:"android"`
		Lite    bool       `json:"lite"`
		Screen  screenSize `json:"screen"`
		Opened  bool       `json:"opened"`
	}
	stateMsg struct {
		T     string  `json:"t"`
		State string  `json:"state"`
		Step  *string `json:"step,omitempty"`
	}
	imageHead struct {
		Mime  string `json:"mime"`
		Bytes int64  `json:"bytes"`
	}
	wireErr struct {
		Code string          `json:"code"`
		Text string          `json:"text"`
		Data json.RawMessage `json:"data,omitempty"`
	}
	resultMsg struct {
		T     string          `json:"t"`
		Call  int64           `json:"call"`
		OK    bool            `json:"ok"`
		Data  json.RawMessage `json:"data,omitempty"`
		Image *imageHead      `json:"image,omitempty"`
		Error *wireErr        `json:"error,omitempty"`
	}
	progressMsg struct {
		T    string `json:"t"`
		Call int64  `json:"call"`
		Text string `json:"text"`
	}
	closedMsg struct {
		T     string `json:"t"`
		Saved bool   `json:"saved"`
	}
	fileHead struct {
		T      string `json:"t"`
		Call   int64  `json:"call"`
		Name   string `json:"name"`
		Size   int64  `json:"size"`
		SHA256 string `json:"sha256"`
	}
)

// decodeFromPage reads a page's ctl text; no cap of its own, as the channel's max message size bounds it.
func decodeFromPage(text []byte) (any, error) {
	m, err := parseObj(text, math.MaxInt)
	if err != nil {
		return nil, err
	}
	return fromPage(m)
}

func fromPage(m obj) (any, error) {
	t, _ := m.str("t")
	var err error
	pick := firstErr
	switch t {
	case "phone":
		var p phoneMsg
		var s obj
		var e1, e2, e3, e4, e5, e6 error
		p.T = t
		p.V, e1 = m.num("v", 1, maxSafeInt)
		p.Name, e2 = m.str("name")
		if e2 == nil && !phoneNameRe.MatchString(p.Name) {
			e2 = refuse("name breaks the phone name rule")
		}
		p.Android, e3 = m.oneOf("android", androids)
		p.Lite, e4 = m.boolean("lite")
		s, e5 = m.object("screen")
		if e5 == nil {
			var w, h, d error
			p.Screen.W, w = s.num("w", 1, maxSafeInt)
			p.Screen.H, h = s.num("h", 1, maxSafeInt)
			p.Screen.DPI, d = s.num("dpi", 1, maxSafeInt)
			e5 = pick(w, h, d)
		}
		p.Opened, e6 = m.boolean("opened")
		if err = pick(e1, e2, e3, e4, e5, e6); err != nil {
			return nil, err
		}
		return p, nil
	case "state":
		s := stateMsg{T: t}
		if s.State, err = m.oneOf("state", listStates); err != nil {
			return nil, err
		}
		if m.has("step") {
			step, err := m.str("step")
			if err != nil {
				return nil, err
			}
			s.Step = &step
		}
		return s, nil
	case "result":
		return result(m)
	case "progress":
		p := progressMsg{T: t}
		var e1, e2 error
		p.Call, e1 = m.num("call", 1, maxSafeInt)
		p.Text, e2 = m.str("text")
		if err = pick(e1, e2); err != nil {
			return nil, err
		}
		return p, nil
	case "ping", "pong":
		n, err := m.num("n", 0, maxSafeInt)
		if err != nil {
			return nil, err
		}
		return numMsg{t, n}, nil
	case "net-open", "net-close", "left-open":
		return bareMsg{t}, nil
	case "closed":
		saved, err := m.boolean("saved")
		if err != nil {
			return nil, err
		}
		return closedMsg{t, saved}, nil
	case "bye":
		why, err := m.oneOf("why", byeWhys)
		if err != nil {
			return nil, err
		}
		return byeMsg{t, why}, nil
	}
	return nil, refuse("a message of an unknown type")
}

func result(m obj) (any, error) {
	call, err := m.num("call", 1, maxSafeInt)
	if err != nil {
		return nil, err
	}
	r := resultMsg{T: "result", Call: call}
	switch string(bytes.TrimSpace(m["ok"])) {
	case "true":
		r.OK = true
		if r.Data, err = m.raw("data"); err != nil {
			return nil, err
		}
		if !m.has("image") {
			return r, nil
		}
		img, err := m.object("image")
		if err != nil {
			return nil, err
		}
		var h imageHead
		var e1, e2 error
		h.Mime, e1 = img.oneOf("mime", []string{"image/png", "image/jpeg"})
		h.Bytes, e2 = img.num("bytes", 1, maxSafeInt)
		if err := firstErr(e1, e2); err != nil {
			return nil, err
		}
		r.Image = &h
		return r, nil
	case "false":
		e, err := m.object("error")
		if err != nil {
			return nil, err
		}
		var we wireErr
		var e1, e2, e3 error
		we.Code, e1 = e.oneOf("code", agentCodes)
		we.Text, e2 = e.str("text")
		if e.has("data") {
			we.Data, e3 = e.raw("data")
		}
		if err := firstErr(e1, e2, e3); err != nil {
			return nil, err
		}
		r.Error = &we
		return r, nil
	}
	return nil, refuse("ok is not true or false")
}

// decodeFromProgram reads a program's ctl text, at most ctlMax bytes (the page's reader; the tests' page uses it).
func decodeFromProgram(text []byte) (any, error) {
	m, err := parseObj(text, ctlMax)
	if err != nil {
		return nil, err
	}
	t, _ := m.str("t")
	switch t {
	case "hello":
		v, err := m.num("v", 1, maxSafeInt)
		if err != nil {
			return nil, err
		}
		return helloMsg{t, v}, nil
	case "call":
		c := callMsg{T: t}
		var e1, e2, e3 error
		c.Call, e1 = m.num("call", 1, maxSafeInt)
		c.Tool, e2 = m.oneOf("tool", agentTools)
		c.Args, e3 = m.raw("args")
		if err := firstErr(e1, e2, e3); err != nil {
			return nil, err
		}
		return c, nil
	case "cancel":
		call, err := m.num("call", 1, maxSafeInt)
		if err != nil {
			return nil, err
		}
		return cancelMsg{t, call}, nil
	case "close":
		save, err := m.boolean("save")
		if err != nil {
			return nil, err
		}
		return closeMsg{t, save}, nil
	case "tick", "net-closed":
		return bareMsg{t}, nil
	case "ping", "pong":
		n, err := m.num("n", 0, maxSafeInt)
		if err != nil {
			return nil, err
		}
		return numMsg{t, n}, nil
	case "bye":
		why, err := m.oneOf("why", byeWhys)
		if err != nil {
			return nil, err
		}
		return byeMsg{t, why}, nil
	}
	return nil, refuse("a message of an unknown type")
}

// decodeFileHead reads the file channel's first text: a file's name (no folder, no control character), its size and
// its SHA-256.
func decodeFileHead(text []byte) (fileHead, error) {
	m, err := parseObj(text, ctlMax)
	if err != nil {
		return fileHead{}, err
	}
	if t, _ := m.str("t"); t != "file" {
		return fileHead{}, refuse("a file channel's first message that is no file head")
	}
	h := fileHead{T: "file"}
	var e1, e2, e3, e4 error
	h.Call, e1 = m.num("call", 1, maxSafeInt)
	h.Name, e2 = m.str("name")
	if e2 == nil && !fileNameOK(h.Name) {
		e2 = refuse("name is not a file's name")
	}
	h.Size, e3 = m.num("size", 1, fileMax)
	h.SHA256, e4 = m.str("sha256")
	if e4 == nil && !sha256Re.MatchString(h.SHA256) {
		e4 = refuse("sha256 is not 64 lower-case hex digits")
	}
	if err := firstErr(e1, e2, e3, e4); err != nil {
		return fileHead{}, err
	}
	return h, nil
}

// fileNameOK: a file's name for the page, without a folder or a control character, of 1 to fileNameMax bytes.
func fileNameOK(name string) bool {
	return name != "" && len(name) <= fileNameMax && !strings.ContainsFunc(name, func(r rune) bool {
		return unicode.IsControl(r) || r == '/' || r == '\\'
	})
}

// encodeWire is a message's ctl text, without HTML escapes (they only make it longer).
func encodeWire(m any) []byte {
	var buf bytes.Buffer
	e := json.NewEncoder(&buf)
	e.SetEscapeHTML(false)
	e.Encode(m)
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
}

// bidiControls make a name read in another order on the accept card.
func bidiControl(r rune) bool {
	return r == 0x061c || r == 0x200e || r == 0x200f || (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069)
}

// whoOf is the client's name for the accept card: control characters and bidi controls out, then at most whoMax
// characters (runes, so an emoji is one), no trimming.
func whoOf(name string) string {
	var b strings.Builder
	n := 0
	for _, r := range name {
		if unicode.IsControl(r) || bidiControl(r) {
			continue
		}
		if n == whoMax {
			break
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}
