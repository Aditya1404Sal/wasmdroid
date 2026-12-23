// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

// wasmdroid-relay is wasmdroid's local relay: a Wisp v1 server on 127.0.0.1 that takes WebSockets from one page origin
// only and refuses connections to this computer, its networks and the special address ranges (policy.go). relay.sh
// and relay.ps1 fetch it, check its SHA-256 and run it. On /adb/ it opens adb's port for a page's phone while the page
// offers it (adb.go).
//
//	wasmdroid-relay [-port 6001] [-adb-port 15555] [-origin https://wasmdroid.dev] [-agent-open]
//
// -agent-open lets an AI agent on this computer open phones in new browser tabs (agentopen.go): its program proves
// itself with the token file the relay writes at its start and removes at its end (token.go).
//
// Exit status: 128 + the signal's number after Ctrl+C or TERM, 3 when the port is in use, 1 or 2 for other failures.
//
// The same program is an AI agent's MCP server on stdio (mcp.go), which its MCP client starts:
//
//	wasmdroid-relay mcp [-origin https://wasmdroid.dev] [-relay-port 6001]
//
// -relay-port, else WASMDROID_RELAY_PORT, is the port of the relay on this computer. It exits with 0 when stdin ends.
package main

import (
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/pion/webrtc/v4"
)

const (
	defaultPort   = 6001
	defaultOrigin = "https://wasmdroid.dev"
	exitInUse     = 3
)

// What it prints once it listens: the page's RELAY_SCRIPT_SAYS for the default origin and port. A terminal gets them in
// the start-up banner's box (banner.go).
const (
	sayRuns    = "Your relay runs on this computer."
	sayLink    = "Open this link to use it: %s/?wisp=ws://127.0.0.1:%d/"
	sayAllow   = "Chrome may ask to let wasmdroid reach devices on your local network: allow it. Press Ctrl+C to stop the relay."
	sayStopped = "The relay stopped."
	sayAgent   = "Your AI agent may open phones in new tabs."
)

// When the port is taken: the command that starts it on another port, from the page's own site.
const (
	sayInUse     = "Port %d on this computer is in use: is the relay already running in another window? Stop what uses the port, or choose another one: %s"
	retryUnix    = "curl -fsSL %s/relay.sh | WASMDROID_RELAY_PORT=6002 sh"
	retryWindows = "$env:WASMDROID_RELAY_PORT = '6002'; irm %s/relay.ps1 | iex"
)

//go:embed LICENSES.md
var licenses string

func main() {
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		os.Exit(mcpMain(os.Args[2:]))
	}
	port := flag.Int("port", defaultPort, "the port on 127.0.0.1 (1 to 65535)")
	adbPort := flag.Int("adb-port", adbBasePort, "phone 0's adb port on 127.0.0.1; phone n's is this plus 2n")
	origin := flag.String("origin", defaultOrigin, "the one page origin whose WebSockets it takes")
	agentOpen := flag.Bool("agent-open", false, "let an AI agent on this computer open phones in new browser tabs")
	showLicenses := flag.Bool("licenses", false, "print the licenses of the relay and of the code built into it")
	flag.Parse()
	if *showLicenses {
		fmt.Print(licenses)
		return
	}
	if flag.NArg() > 0 || *port < 1 || *port > 65535 {
		fmt.Fprintln(os.Stderr, "wasmdroid-relay: give -port a number from 1 to 65535 (and no other arguments).")
		os.Exit(2)
	}
	if last := 65535 - 2*(adbPhones-1); *adbPort < 1 || *adbPort > last {
		fmt.Fprintf(os.Stderr, "wasmdroid-relay: give -adb-port a number from 1 to %d (phone %d's port is it plus %d).\n", last, adbPhones-1, 2*(adbPhones-1))
		os.Exit(2)
	}
	o := normalizeOrigin(*origin)
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(*port)))
	if err != nil {
		if addrInUse(err) {
			fmt.Fprintln(os.Stderr, inUseText(*port, o, runtime.GOOS))
			os.Exit(exitInUse)
		}
		fmt.Fprintf(os.Stderr, "The relay could not listen on 127.0.0.1:%d: %v\n", *port, err)
		os.Exit(1)
	}
	s := newServer(o, *adbPort)
	token, removeToken, err := writeToken(tokenDir(), *port)
	if err != nil {
		// The relay's own work does not need it: only an agent's program does.
		fmt.Fprintf(os.Stderr, "The relay could not write its token file, so an AI agent's program cannot ask it to open phones: %v\n", err)
		token, removeToken = "", func() {}
	}
	s.agent = newAgentOpen(o, *port, *agentOpen, token, os.Stdout)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	terminal, width, enable := terminalOut(os.Stdout)
	lk := lookFrom(os.Getenv, terminal, width, runtime.GOOS)
	restore := func() {}
	if lk.colours != 0 {
		// Escape sequences go on only for a banner; if they will not, the plain lines.
		if r, ok := enable(); ok {
			restore = r
		} else {
			lk = look{}
		}
	}
	code := run(ln, os.Stdout, s, *port, sig, lk)
	restore()
	removeToken()
	os.Exit(code)
}

// mcpConfig is what `wasmdroid-relay mcp` takes: the site of its links and the port of the relay on this computer.
type mcpConfig struct {
	Origin    string
	RelayPort int
}

// mcpFlags reads mcp's flags; what is wrong with them goes to stderr.
func mcpFlags(args []string, getenv func(string) string, stderr io.Writer) (mcpConfig, error) {
	fs := flag.NewFlagSet("wasmdroid-relay mcp", flag.ContinueOnError)
	fs.SetOutput(stderr)
	origin := fs.String("origin", defaultOrigin, "the site whose links connect_phone takes")
	port := fs.Int("relay-port", defaultPort, "the port of the relay on this computer (else WASMDROID_RELAY_PORT)")
	if err := fs.Parse(args); err != nil {
		return mcpConfig{}, err
	}
	bad := func(why string) (mcpConfig, error) {
		fmt.Fprintf(stderr, "wasmdroid-relay mcp: %s.\n", why)
		return mcpConfig{}, errors.New(why)
	}
	if fs.NArg() > 0 {
		return bad("it takes -origin and -relay-port only, and no other arguments")
	}
	given := false
	fs.Visit(func(f *flag.Flag) { given = given || f.Name == "relay-port" })
	if env := getenv("WASMDROID_RELAY_PORT"); !given && env != "" {
		n, err := strconv.Atoi(env)
		if err != nil || n < 1 || n > 65535 {
			return bad("give WASMDROID_RELAY_PORT a number from 1 to 65535")
		}
		*port = n
	}
	if *port < 1 || *port > 65535 {
		return bad("give -relay-port a number from 1 to 65535")
	}
	return mcpConfig{Origin: normalizeOrigin(*origin), RelayPort: *port}, nil
}

// linkTune changes pion's settings for the program's links: nil but in the tests, which keep pion on loopback.
var linkTune func(*webrtc.SettingEngine)

// newMCPServer is the server mcp runs; c names the site of its links and the relay on this computer.
func newMCPServer(c mcpConfig) *Server {
	s := &Server{Phones: &Phones{}, Now: time.Now}
	link := &Link{Origin: c.Origin, Now: time.Now, tune: linkTune, drop: s.Phones.Drop}
	s.Link, s.Open = link, &Opened{Link: link, Port: c.RelayPort}
	return s
}

// mcpMain runs the MCP server on stdio until stdin ends or a signal comes; it returns the exit status.
func mcpMain(args []string) int {
	c, err := mcpFlags(args, os.Getenv, os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return 2
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	ctx, cancel := context.WithCancel(context.Background())
	caught := make(chan os.Signal, 1)
	go func() {
		s := <-sig
		caught <- s
		cancel()
	}()
	err = newMCPServer(c).Serve(ctx, os.Stdin, os.Stdout)
	cancel()
	select {
	case s := <-caught:
		if n, ok := s.(syscall.Signal); ok {
			return 128 + int(n)
		}
		return 1
	default:
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "wasmdroid-relay mcp: %v\n", err)
		return 1
	}
	return 0
}

// server sends /adb/ to adb, /agent/open and /agent/ to the agent's open check and every other path to the Wisp relay.
type server struct {
	*Relay
	adb   *Adb
	agent *AgentOpen // nil: no open check (tests)
}

func newServer(origin string, adbPort int) server {
	return server{Relay: &Relay{Origin: origin}, adb: &Adb{Origin: origin, BasePort: adbPort}}
}

func (s server) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if req.URL.Path == "/adb/" {
		s.adb.ServeHTTP(w, req)
		return
	}
	if s.agent != nil && (req.URL.Path == "/agent/open" || req.URL.Path == "/agent/") {
		s.agent.ServeHTTP(w, req)
		return
	}
	s.Relay.ServeHTTP(w, req)
}

// run serves on ln until a signal comes, then prints sayStopped; it returns the exit status. lk is how it prints.
func run(ln net.Listener, out io.Writer, r server, port int, sig <-chan os.Signal, lk look) int {
	// No log: the server's own error lines could name addresses.
	srv := &http.Server{Handler: r, ReadHeaderTimeout: 10 * time.Second, ErrorLog: log.New(io.Discard, "", 0)}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	agent := r.agent != nil && r.agent.Allow
	if banner := bannerText(lk, r.Origin, port, agent); banner != "" {
		fmt.Fprint(out, banner)
	} else if agent {
		fmt.Fprintf(out, "%s\n"+sayLink+"\n%s\n%s\n", sayRuns, r.Origin, port, sayAgent, sayAllow)
	} else {
		fmt.Fprintf(out, "%s\n"+sayLink+"\n%s\n", sayRuns, r.Origin, port, sayAllow)
	}
	select {
	case s := <-sig:
		srv.Close()
		fmt.Fprintln(out, sayStopped)
		if n, ok := s.(syscall.Signal); ok {
			return 128 + int(n)
		}
		return 1
	case err := <-served:
		fmt.Fprintf(os.Stderr, "The relay stopped: %v\n", err)
		return 1
	}
}

// normalizeOrigin takes an origin as a browser sends it: lower case, no trailing /; empty is the default.
func normalizeOrigin(s string) string {
	s = strings.ToLower(strings.TrimRight(strings.TrimSpace(s), "/"))
	if s == "" {
		return defaultOrigin
	}
	return s
}

func inUseText(port int, origin, goos string) string {
	retry := retryUnix
	if goos == "windows" {
		retry = retryWindows
	}
	return fmt.Sprintf(sayInUse, port, fmt.Sprintf(retry, origin))
}

func addrInUse(err error) bool { return isAny(err, addrInUseErrors) }

func isRefused(err error) bool { return isAny(err, refusedErrors) }

func isAny(err error, list []error) bool {
	for _, e := range list {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}
