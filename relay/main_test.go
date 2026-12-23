// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"regexp"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestMain runs main instead of the tests when a test starts this program with WASMDROID_RELAY_ARGS.
func TestMain(m *testing.M) {
	// No test writes a token file into the person's own relay folder.
	dir := ""
	if os.Getenv("WASMDROID_RELAY_DIR") == "" {
		dir, _ = os.MkdirTemp("", "relay-test-")
		os.Setenv("WASMDROID_RELAY_DIR", dir)
	}
	if args, ok := os.LookupEnv("WASMDROID_RELAY_ARGS"); ok {
		// A test's program keeps its links' pion on loopback.
		if os.Getenv("WASMDROID_TEST_PION") == "loopback" {
			linkTune = loopbackPion
		}
		os.Args = append([]string{"wasmdroid-relay"}, strings.Fields(args)...)
		main()
		os.Exit(0)
	}
	code := m.Run()
	if dir != "" {
		os.RemoveAll(dir)
	}
	os.Exit(code)
}

// What it prints in the plain look, for the default origin and port: the page's RELAY_SCRIPT_SAYS (scripts.test.mjs
// checks the page's file against these constants).
func TestPrintsThreeLinesThenStoppedOnSignal(t *testing.T) {
	runUntilStopped(t, look{}, "Your relay runs on this computer.\n"+
		"Open this link to use it: https://wasmdroid.dev/?wisp=ws://127.0.0.1:6001/\n"+
		"Chrome may ask to let wasmdroid reach devices on your local network: allow it. Press Ctrl+C to stop the relay.\n")
}

// In a terminal it prints the banner instead, and the same last line.
func TestPrintsBannerThenStoppedOnSignal(t *testing.T) {
	lk := lookFrom(envOf("COLORTERM", "truecolor", "TERM", "xterm"), true, 120, "darwin")
	banner := bannerText(lk, defaultOrigin, defaultPort, false)
	if !strings.Contains(banner, "https://wasmdroid.dev/?wisp=ws://127.0.0.1:6001/") {
		t.Fatalf("banner %q", banner)
	}
	runUntilStopped(t, lk, banner)
}

// runUntilStopped runs the relay on a free port for the default origin and port until it printed want, then sends
// Ctrl+C: it must exit with 130 after "The relay stopped." and free the port.
func runUntilStopped(t *testing.T, lk look, want string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	var out syncBuffer
	sig := make(chan os.Signal, 1)
	code := make(chan int, 1)
	go func() { code <- run(ln, &out, newServer(normalizeOrigin(""), testAdbBase), defaultPort, sig, lk) }()
	for deadline := time.Now().Add(5 * time.Second); out.String() != want; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("printed %q", out.String())
		}
	}
	sig <- os.Interrupt
	if c := <-code; c != 130 {
		t.Fatalf("exit status %d, want 130", c)
	}
	if got := out.String(); got != want+"The relay stopped.\n" {
		t.Fatalf("printed %q", got)
	}
	// The port is free again.
	again, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("the port stayed taken: %v", err)
	}
	again.Close()
}

func TestNormalizeOrigin(t *testing.T) {
	for in, want := range map[string]string{
		"": "https://wasmdroid.dev", " ": "https://wasmdroid.dev", "/": "https://wasmdroid.dev",
		"https://test.wasmdroid.dev": "https://test.wasmdroid.dev", " HTTPS://Test.Wasmdroid.dev/ ": "https://test.wasmdroid.dev",
		"http://127.0.0.1:8497//": "http://127.0.0.1:8497",
	} {
		if got := normalizeOrigin(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestPortInUse(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	_, err = net.Listen("tcp", ln.Addr().String())
	if err == nil || !addrInUse(err) {
		t.Fatalf("second listen: %v, want in use", err)
	}
	if got := inUseText(6001, defaultOrigin, "darwin"); got != "Port 6001 on this computer is in use: is the relay already running in another window? Stop what uses the port, or choose another one: curl -fsSL https://wasmdroid.dev/relay.sh | WASMDROID_RELAY_PORT=6002 sh" {
		t.Errorf("unix: %q", got)
	}
	if got := inUseText(6001, defaultOrigin, "windows"); got != "Port 6001 on this computer is in use: is the relay already running in another window? Stop what uses the port, or choose another one: $env:WASMDROID_RELAY_PORT = '6002'; irm https://wasmdroid.dev/relay.ps1 | iex" {
		t.Errorf("windows: %q", got)
	}
}

func TestLicenses(t *testing.T) {
	for _, s := range []string{"MIT", "Android robot is reproduced or modified from work created and shared by Google", "https://creativecommons.org/licenses/by/3.0/", "github.com/coder/websocket (ISC)", "Copyright (c) 2025 Coder", "Copyright 2009 The Go Authors."} {
		if !strings.Contains(licenses, s) {
			t.Errorf("LICENSES.md lacks %q", s)
		}
	}
}

// Every module built into the program is a row of LICENSES.md's table with its version, and each of its licences has
// its text under a heading that names the module.
func TestLicensesNameEveryModule(t *testing.T) {
	bi, ok := debug.ReadBuildInfo()
	if !ok || len(bi.Deps) == 0 {
		t.Fatal("no build info")
	}
	rows := map[string][2]string{}
	for _, m := range regexp.MustCompile(`(?m)^\| (\S+) \| (v\S+) \| ([^|]+?) \|$`).FindAllStringSubmatch(licenses, -1) {
		rows[m[1]] = [2]string{m[2], m[3]}
	}
	modulePath := regexp.MustCompile(`[a-z0-9.-]+\.[a-z]+/[A-Za-z0-9._/-]+`)
	headings := regexp.MustCompile(`(?m)^## (.+)$`).FindAllStringSubmatch(licenses, -1)
	built := map[string]bool{}
	for _, d := range bi.Deps {
		if d.Replace != nil {
			d = d.Replace
		}
		built[d.Path] = true
		row, ok := rows[d.Path]
		if !ok || row[0] != d.Version {
			t.Errorf("%s %s: LICENSES.md's row %v", d.Path, d.Version, row)
			continue
		}
		for _, l := range strings.Split(row[1], " and ") {
			if !slices.ContainsFunc(headings, func(h []string) bool {
				return strings.HasSuffix(h[1], " ("+l+")") && slices.Contains(modulePath.FindAllString(h[1], -1), d.Path)
			}) {
				t.Errorf("%s: no %s text under a heading that names it", d.Path, l)
			}
		}
	}
	for p := range rows {
		if !built[p] {
			t.Errorf("LICENSES.md has a row for %s, which is not built in", p)
		}
	}
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// A pipe is no terminal, and what terminalOut hands back can be called.
func TestTerminalOutOnAPipe(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	terminal, width, enable := terminalOut(w)
	if terminal || width != 0 || enable == nil {
		t.Fatalf("terminal %v, width %d, enable nil %v", terminal, width, enable == nil)
	}
	if restore, _ := enable(); restore != nil {
		restore()
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

// A write that fails does not stop the relay from serving until the signal.
func TestRunServesWhenWritesFail(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	sig := make(chan os.Signal, 1)
	code := make(chan int, 1)
	go func() {
		code <- run(ln, failingWriter{}, newServer(defaultOrigin, testAdbBase), defaultPort, sig, look{colours24, 120})
	}()
	var conn net.Conn
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if conn, err = net.Dial("tcp", addr); err == nil {
			conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("not serving: %v", err)
		}
	}
	select {
	case c := <-code:
		t.Fatalf("run returned %d before the signal", c)
	case <-time.After(100 * time.Millisecond):
	}
	sig <- os.Interrupt
	if c := <-code; c != 130 {
		t.Fatalf("exit status %d, want 130", c)
	}
}

// -adb-port is phone 0's port, and phone 7's (it plus 14) must be one too; each phone listens on 127.0.0.1 only.
func TestAdbPortFlag(t *testing.T) {
	for _, p := range []string{"0", "-1", "65522", "70000"} {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		cmd := exec.CommandContext(ctx, os.Args[0])
		// -port 6002, a test port, in case the check ever let it listen.
		cmd.Env = append(os.Environ(), "WASMDROID_RELAY_ARGS=-port 6002 -adb-port "+p)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		err := cmd.Run()
		cancel()
		if cmd.ProcessState == nil {
			t.Fatal(err)
		}
		if code := cmd.ProcessState.ExitCode(); code != 2 || !strings.Contains(stderr.String(), "-adb-port") {
			t.Errorf("-adb-port %s: exit status %d, %q", p, code, stderr.String())
		}
	}
	var mu sync.Mutex
	var got []net.Listener
	srv, _ := adbServer(t, testAdbBase, func(a *Adb) {
		a.Listen = func(network, address string) (net.Listener, error) {
			ln, err := net.Listen(network, address)
			if err == nil {
				mu.Lock()
				got = append(got, ln)
				mu.Unlock()
			}
			return ln, err
		}
	})
	tb := adbDial(t, srv)
	tb.offer(0, testAdbBase)
	tb.offer(7, testAdbBase+14)
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 {
		t.Fatalf("%d listeners", len(got))
	}
	for _, ln := range got {
		if a, ok := ln.Addr().(*net.TCPAddr); !ok || !a.IP.Equal(net.IPv4(127, 0, 0, 1)) {
			t.Errorf("a phone listens on %v", ln.Addr())
		}
	}
}

// mcp's flags: -origin and -relay-port, else WASMDROID_RELAY_PORT, else 6001.
func TestMainMcpSubcommand(t *testing.T) {
	env := func(port string) func(string) string {
		return func(k string) string {
			if k == "WASMDROID_RELAY_PORT" {
				return port
			}
			return ""
		}
	}
	for _, c := range []struct {
		args string
		port string
		want mcpConfig
	}{
		{"", "", mcpConfig{"https://wasmdroid.dev", 6001}},
		{"-origin http://127.0.0.1:8505 -relay-port 6002", "", mcpConfig{"http://127.0.0.1:8505", 6002}},
		{"-origin HTTPS://Test.Wasmdroid.dev/", "6003", mcpConfig{"https://test.wasmdroid.dev", 6003}},
		{"-relay-port 6002", "6003", mcpConfig{"https://wasmdroid.dev", 6002}},
		{"-relay-port 6002", "not a port", mcpConfig{"https://wasmdroid.dev", 6002}},
	} {
		var stderr bytes.Buffer
		got, err := mcpFlags(strings.Fields(c.args), env(c.port), &stderr)
		if err != nil || got != c.want || stderr.Len() > 0 {
			t.Errorf("%q with %q: %+v %v %q", c.args, c.port, got, err, stderr.String())
		}
	}
	for _, c := range []struct{ args, port, says string }{
		{"-bogus", "", "flag provided but not defined: -bogus"},
		{"extra", "", "no other arguments"},
		{"-relay-port 0", "", "give -relay-port a number from 1 to 65535"},
		{"-relay-port 65536", "", "give -relay-port a number from 1 to 65535"},
		{"", "x", "give WASMDROID_RELAY_PORT a number from 1 to 65535"},
		{"", "70000", "give WASMDROID_RELAY_PORT a number from 1 to 65535"},
	} {
		var stderr bytes.Buffer
		if _, err := mcpFlags(strings.Fields(c.args), env(c.port), &stderr); err == nil || !strings.Contains(stderr.String(), c.says) {
			t.Errorf("%q with %q: %v %q", c.args, c.port, err, stderr.String())
		}
	}

	// The program: mcp answers on stdio and exits 0 when stdin ends; a bad flag exits 2.
	stdin := `{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {"protocolVersion": "2025-06-18", "capabilities": {}, "clientInfo": {"name": "t", "version": "1"}}}` + "\n" +
		`{"jsonrpc": "2.0", "method": "notifications/initialized"}` + "\n" + `{"jsonrpc": "2.0", "id": 2, "method": "tools/list"}` + "\n"
	out, stderr, code := runProgram(t, "mcp -origin http://127.0.0.1:8505 -relay-port 6002", stdin, "", nil)
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if code != 0 || stderr != "" || len(lines) != 2 || !strings.Contains(lines[0], `"serverInfo":{"name":"wasmdroid","version":"0.0.3"}`) || !strings.Contains(lines[1], `"name":"ask_person"`) {
		t.Errorf("mcp: exit status %d, stderr %q, stdout %q", code, stderr, out)
	}
	if _, _, code := runProgram(t, "mcp", stdin, "", []string{"WASMDROID_RELAY_PORT=6003"}); code != 0 {
		t.Errorf("mcp with WASMDROID_RELAY_PORT: exit status %d", code)
	}
	for _, args := range []string{"mcp -bogus", "mcp extra", "mcp -port 6002"} {
		if out, stderr, code := runProgram(t, args, stdin, "", nil); code != 2 || out != "" || stderr == "" {
			t.Errorf("%s: exit status %d, stdout %q, stderr %q", args, code, out, stderr)
		}
	}
	if _, _, code := runProgram(t, "mcp", "", "", []string{"WASMDROID_RELAY_PORT=x"}); code != 2 {
		t.Errorf("a bad WASMDROID_RELAY_PORT: exit status %d", code)
	}

	// Plain flags still start the relay, on a port the system picked.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0])
	cmd.Env = append(os.Environ(), "WASMDROID_RELAY_ARGS=-port "+strconv.Itoa(port)+" -adb-port 15591")
	var relayOut syncBuffer
	cmd.Stdout = &relayOut
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(10 * time.Second); !strings.Contains(relayOut.String(), "Your relay runs on this computer."); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			cmd.Process.Kill()
			t.Fatalf("the relay printed %q", relayOut.String())
		}
	}
	cmd.Process.Signal(os.Interrupt)
	cmd.Wait()
	if code := cmd.ProcessState.ExitCode(); code != 130 || !strings.Contains(relayOut.String(), "127.0.0.1:"+strconv.Itoa(port)) {
		t.Errorf("the relay: exit status %d, %q", code, relayOut.String())
	}
}

// mcp writes nothing: its HOME, its working folder and its TMPDIR stay empty through a session.
func TestMCPWritesNothing(t *testing.T) {
	home, work, tmp := t.TempDir(), t.TempDir(), t.TempDir()
	// The link's site: a port on this computer that answers nothing.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	origin := "http://" + ln.Addr().String()
	ln.Close()
	var lines []string
	for i, m := range []string{
		`"method": "initialize", "params": {"protocolVersion": "2025-06-18", "capabilities": {}, "clientInfo": {"name": "t", "version": "1"}}`,
		`"method": "tools/list"`, `"method": "ping"`,
		`"method": "tools/call", "params": {"name": "list_phones", "arguments": {}}`,
		`"method": "tools/call", "params": {"name": "connect_phone", "arguments": {"link": "` + origin + `/ai#ai=AAAAAAAAAAAAAAAAAAAAAA"}}`,
		`"method": "tools/call", "params": {"name": "screenshot", "arguments": {"phone": "shopping@17"}}`,
	} {
		lines = append(lines, fmt.Sprintf(`{"jsonrpc": "2.0", "id": %d, %s}`, i, m))
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe)
	cmd.Env = append(os.Environ(), "WASMDROID_RELAY_ARGS=mcp -origin "+origin, "HOME="+home, "TMPDIR="+tmp, "USERPROFILE="+home)
	cmd.Dir = work
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	outPipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	io.WriteString(in, strings.Join(lines, "\n")+"\n")
	// Every answer comes before stdin ends, which would cancel the calls in flight.
	r := bufio.NewReader(outPipe)
	ids := map[string]bool{}
	for len(ids) < len(lines) {
		l, err := r.ReadString('\n')
		if err != nil {
			t.Fatalf("after %d answers: %v", len(ids), err)
		}
		var m struct{ ID json.RawMessage }
		json.Unmarshal([]byte(l), &m)
		ids[string(m.ID)] = true
	}
	in.Close()
	cmd.Wait()
	if code := cmd.ProcessState.ExitCode(); code != 0 || stderr.Len() > 0 {
		t.Errorf("exit status %d, stderr %q", code, stderr.String())
	}
	for _, dir := range []string{home, work, tmp} {
		if names, err := os.ReadDir(dir); err != nil || len(names) != 0 {
			t.Errorf("%s holds %v (%v)", dir, names, err)
		}
	}
}

// runProgram runs this test binary as the program with args (TestMain), stdin given, in dir (or here); it gives the
// program's stdout, stderr and exit status.
func runProgram(t *testing.T, args, stdin, dir string, env []string) (string, string, int) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe)
	cmd.Env = append(append(os.Environ(), "WASMDROID_RELAY_ARGS="+args), env...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(stdin)
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	err = cmd.Run()
	if cmd.ProcessState == nil {
		t.Fatal(err)
	}
	return out.String(), stderr.String(), cmd.ProcessState.ExitCode()
}
