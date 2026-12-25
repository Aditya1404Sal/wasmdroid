<!-- SPDX-License-Identifier: MIT -->
<!-- Copyright (C) 2026 Aditya Salunkhe -->

# wasmdroid's local relay

The phone on wasmdroid.dev reaches the internet through a Wisp server (TCP and UDP over one WebSocket). wasmdroid runs
one in Finland; this folder is the one you can run on your own computer instead, so the phone's traffic goes through
your own connection. The page's relay guide gives the one-line commands:

```
curl -fsSL https://wasmdroid.dev/relay.sh | sh        # macOS, Linux
irm https://wasmdroid.dev/relay.ps1 | iex             # Windows (PowerShell 5.1 or newer)
```

- `relay.sh`, `relay.ps1`: the scripts the site serves at `/relay.sh` and `/relay.ps1`. Each picks this computer's
  program, fetches it from `https://wasmdroid.dev/relay/` into `~/.wasmdroid-relay` only when that folder does not hold
  it yet, checks its SHA-256 against the one the script pins, and runs it. They need nothing but curl or PowerShell: no
  Python, no administrator rights, nothing outside their folder.
- `wasmdroid-relay` (the Go files here, module `wasmdroid-relay`): a Wisp v1 server on 127.0.0.1 only (port 6001, or
  `WASMDROID_RELAY_PORT` through the scripts). It takes a WebSocket only from the page's origin
  (`https://wasmdroid.dev`, or `WASMDROID_RELAY_ORIGIN`), and refuses connections to this computer, to its networks and
  to the special address ranges (loopback, private, link-local, unique local, 100.64.0.0/10, multicast, reserved,
  documentation, 6to4; the IPv4 address inside IPv4-mapped and NAT64 addresses), checked after the name lookup on the
  address it connects to. It writes no log, prints the page's link once it listens, and stops on Ctrl+C. In a terminal
  it shows a banner (the mascot, the wordmark and those lines in a box); with `NO_COLOR` set, `TERM=dumb`, or its output
  in a pipe or a file, it prints the plain lines. So it does in a terminal narrower than 73 columns and in a Windows
  console outside Windows Terminal; under 107 columns the banner has no mascot.
- adb: the program also lets adb on this computer (Android Studio's included) reach the phone in a browser tab. With
  adb allowed in the page's Debug panel, the tab opens a second WebSocket, on `/adb/` (protocol `wasmdroid-adb.1`, from
  the page's origin only), and offers its phone number n (0 to 7, one per tab); while it does, the program listens on
  127.0.0.1 port 15555 + 2n (`-adb-port` sets phone 0's; the others follow), so `adb connect 127.0.0.1:15555` reaches
  phone 0. Nothing listens before a tab offers its phone, and the port closes when the tab withdraws it or closes. One
  adb client per phone at a time; a phone another tab holds, or a port in use, is answered busy. At most 1 MiB per
  connection goes to the tab before the tab confirms it has passed those bytes on to the phone. An adb client that
  leaves 1 MiB of the phone's bytes unread for 5 seconds, or 16 MiB at all, is closed.
- `agent.sh`, `agent.ps1`: the scripts the site serves at `/agent.sh` and `/agent.ps1`, which set up the program for an AI
  agent (see AI agents below).
- `build.sh`: the build of the six programs the scripts fetch, and their `SHA256SUMS`.
- `scripts.test.mjs`: the scripts' checks (Node, no dependencies); `go test ./...`: the program's.

## AI agents

The same program also serves an AI agent that drives a phone in the page: through a link you give it, or in phones of its
own. Two scripts and one subcommand do it, and none of them starts the relay.

```
curl -fsSL https://wasmdroid.dev/agent.sh | sh        # macOS, Linux
irm https://wasmdroid.dev/agent.ps1 | iex             # Windows (PowerShell 5.1 or newer)
```

- `agent.sh`, `agent.ps1` fetch this computer's program from `https://wasmdroid.dev/relay/` into `~/.wasmdroid-relay`
  (`WASMDROID_RELAY_DIR` names another folder), check its SHA-256 against the one the script pins, and keep it under the
  fixed name `~/.wasmdroid-relay/wasmdroid-relay`. If the `claude` command is on the PATH and has no wasmdroid entry,
  they add one to Claude Code (user scope); for any other client they print the command. They write nothing outside
  that folder but Claude Code's own entry. `WASMDROID_RELAY_ORIGIN` names another site than wasmdroid.dev, and
  `WASMDROID_RELAY_PORT` another relay port than 6001; the entry then names them.
- `wasmdroid-relay mcp [-origin ORIGIN] [-relay-port PORT]` is the MCP server the client starts: JSON-RPC 2.0 on stdio,
  one message a line, protocol revisions 2025-06-18, 2025-03-26 and 2024-11-05. It answers `initialize`, `ping` and
  `tools/list` at once, before any link. Its 21 tools are in `tools.json`: `connect_phone`, `list_phones`, `open_phone`,
  `close_phone`, `screenshot`, `snapshot`, `tap`, `fill`, `type`, `press`, `swipe`, `scroll`, `wait_for`,
  `install_app`, `launch_app`, `stop_app`, `list_apps`, `open_url`, `logs`, `crashes` and `ask_person`. It exits when
  stdin ends.
- A link: the person turns on Let an AI use this phone in the page's AI panel and gives the agent the link (it ends in
  `/ai#ai=` and 22 characters). `connect_phone` joins the link's room on the site (`/link/`), shows two check words
  for the person to compare, and after the person's Accept talks to the page over WebRTC data channels, with pion
  (see `LICENSES.md`): one for the calls, one for an app file, and one that carries the phone's internet through this
  computer. The link's secret reaches no wasmdroid server; it does pass through your AI provider when you paste it into
  the chat.
- Phones of its own: `-agent-open` (or `WASMDROID_AGENT=open` for relay.sh and relay.ps1: with a pipe, put it on `sh`, as in
  `curl -fsSL https://wasmdroid.dev/relay.sh | WASMDROID_AGENT=open sh`, or in PowerShell
  `$env:WASMDROID_AGENT = 'open'; irm https://wasmdroid.dev/relay.ps1 | iex`) starts the relay so that the
  agent can open phones in new tabs of your default browser (`WASMDROID_BROWSER` names another: an app name on macOS, or
  a program that takes the address). Only the agent's program on this computer can ask: the relay writes
  `agent-<port>.token` (32 random bytes in hex, mode 0600) into its folder at its start and removes it at its end; the
  agent's program needs it for `/agent/open` (no Origin header, Host 127.0.0.1, `Authorization: Bearer`). Each tab it
  opens checks in on `/agent/` (protocol `wasmdroid-agent.1`, from the page's origin only) with a single-use id that
  lives two minutes. Opened phones are lite Android 17 phones at 480p by default.
- What is never written: the relay and the MCP server write no log and nothing to disk but that token file (and, in
  the program's folder, the program, which the scripts put there, and its fixed-name link). The link, its secret, the
  check words and the phone's pictures are held in memory and are gone when the program ends.

## Build

With Go 1.26.4 (`build.sh` asks for exactly that version, so that the bytes match):

```
relay/build.sh /path/outside/the/repo
```

It writes `wasmdroid-relay-{darwin,linux}-{amd64,arm64}`, `wasmdroid-relay-windows-{amd64,arm64}.exe` and
`SHA256SUMS`. The build is reproducible: no cgo, no file paths, no build id and no version-control stamp in the
programs, so the same source and the same Go give the same bytes. After a change to the program, paste the new
`SHA256SUMS` into all four scripts (the `SUMS` of relay.sh and agent.sh, the `$Sums` of relay.ps1 and agent.ps1). The site's assembly (`site/build-site.sh`,
`RELAY_BIN_DIR`) refuses programs whose sums differ from the scripts' pins.

## Check the SHA-256s

Build it yourself and compare your `SHA256SUMS` with the lines in `relay.sh` (or `relay.ps1`, `agent.sh`, `agent.ps1`), or check what the site
serves, for example on a Mac with Apple silicon:

```
curl -fsSL https://wasmdroid.dev/relay/wasmdroid-relay-darwin-arm64 | shasum -a 256
```

## Tests

```
cd relay && go test ./...
UNKERNEL_DIR=<the unkernel tree> RELAY_BIN_DIR=<build.sh's folder> node --test relay/scripts.test.mjs
```

## Licenses

MIT. The programs also carry Go's standard library (BSD-3-Clause),
[github.com/coder/websocket](https://github.com/coder/websocket) (ISC) and
[github.com/pion/webrtc](https://github.com/pion/webrtc) (MIT) with the modules it needs for the AI link;
`LICENSES.md` lists every module with its version and licence and has each text, and `wasmdroid-relay -licenses` prints
them.
