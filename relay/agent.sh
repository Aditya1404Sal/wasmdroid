#!/bin/sh
# SPDX-License-Identifier: MIT
# Copyright (C) 2026 Aditya Salunkhe
# Sets up wasmdroid's program for your AI agent, for macOS and Linux. It fetches wasmdroid-relay, one small open-source
# program (MIT: https://github.com/Aditya1404Sal/wasmdroid/tree/main/relay), into the folder of relay.sh, checks its
# SHA-256 and keeps it under the fixed name ~/.wasmdroid-relay/wasmdroid-relay. Your AI client starts that program as
# its MCP server (`wasmdroid-relay mcp`), which lets the agent drive a phone that you give it a link to. If the
# `claude` command is on your PATH, it adds the server to Claude Code; for any other client it prints the command.
# It does not start the relay, and it writes nothing outside its folder but Claude Code's own entry (when it adds one).
#
#   curl -fsSL https://wasmdroid.dev/agent.sh | sh
#
# WASMDROID_RELAY_DIR: its folder (default ~/.wasmdroid-relay). WASMDROID_RELAY_ORIGIN: the site of the links
# (default https://wasmdroid.dev). WASMDROID_RELAY_PORT: the port of the relay your AI agent reaches (default 6001); the
# entry names it when it is another one.

PORT=${WASMDROID_RELAY_PORT:-6001}
ORIGIN=${WASMDROID_RELAY_ORIGIN:-https://wasmdroid.dev}
FROM=https://wasmdroid.dev/relay

# Each system's program and its SHA-256: SHA256SUMS of relay/build.sh, as is (relay.sh holds the same lines).
SUMS='
c99a5566074666eb8d894ed7e48e383c0a407105e055e887c3273ff3179acee8  wasmdroid-relay-darwin-amd64
f015e00b14231a407a6e58b06f6bace8ad06608956df8d0bd4d82c0ae6099b74  wasmdroid-relay-darwin-arm64
258a0036599dac72ac97d11390380d158cfb2a86a233c082ff520530d2f061e9  wasmdroid-relay-linux-amd64
7f44a78beb47690778d537c623de5dab9a56c4de7206aec1df689fabcbea0f20  wasmdroid-relay-linux-arm64
fbfa7a3e92215563b737b381589baee5220b657338c3b95e99a769b999589db9  wasmdroid-relay-windows-amd64.exe
6d1d9d658fae2e80f7fbd198be18f94ba44ba819a2241bd0047aabe512150561  wasmdroid-relay-windows-arm64.exe
'

say() { printf '%s\n' "$*"; }
fail() { printf '%s\n' "$*" >&2; exit 1; }

# The SHA-256 SUMS gives a program.
pinned() {
	printf '%s\n' "$SUMS" | while read -r sum name; do
		if [ "$name" = "$1" ]; then
			printf '%s\n' "$sum"
		fi
	done
}

# A file's SHA-256, with the tool each system has; nothing for a missing file.
sha256() {
	[ -f "$1" ] || return 0
	if [ "$os" = Darwin ]; then
		set -- "$(shasum -a 256 <"$1")"
	else
		set -- "$(sha256sum <"$1")"
	fi
	printf '%s\n' "${1%% *}"
}

main() {
	case $PORT in
	'' | 0* | *[!0-9]* | ??????*) fail "WASMDROID_RELAY_PORT=$PORT: give a port number from 1 to 65535." ;;
	esac
	[ "$PORT" -le 65535 ] || fail "WASMDROID_RELAY_PORT=$PORT: give a port number from 1 to 65535."

	os=$(uname -s)
	arch=$(uname -m)
	case $os/$arch in
	Darwin/arm64) name=wasmdroid-relay-darwin-arm64 ;;
	Darwin/x86_64) name=wasmdroid-relay-darwin-amd64 ;;
	Linux/x86_64) name=wasmdroid-relay-linux-amd64 ;;
	Linux/aarch64 | Linux/arm64) name=wasmdroid-relay-linux-arm64 ;;
	*) fail "The program runs on macOS and on Linux with a 64-bit Intel, AMD or ARM processor; this computer is $os $arch. On Windows, run in PowerShell: irm https://wasmdroid.dev/agent.ps1 | iex" ;;
	esac
	tool=sha256sum
	[ "$os" != Darwin ] || tool=shasum
	command -v "$tool" >/dev/null 2>&1 || fail "The program's check needs $tool, which this computer does not have. Install it (on Linux it comes with coreutils or busybox), then run this script again."
	command -v curl >/dev/null 2>&1 || fail "The program's download needs curl. Install it, then run this script again."

	sum=$(pinned "$name")
	[ -n "$sum" ] || fail "This script names no program for $name."
	dir=${WASMDROID_RELAY_DIR:-$HOME/.wasmdroid-relay}
	relay=$dir/$name
	if [ "$(sha256 "$relay")" != "$sum" ]; then
		say "Fetching wasmdroid's program into $dir..."
		mkdir -p "$dir" || fail "Could not make the folder $dir."
		rm -f "$relay.part"
		if ! curl -fsSL --proto '=https' -o "$relay.part" "$FROM/$name"; then
			rm -f "$relay.part"
			fail "The download of the program failed (see above). Check your internet connection, then run this script again."
		fi
		if [ "$(sha256 "$relay.part")" != "$sum" ]; then
			rm -f "$relay.part"
			fail "The program from $FROM/$name is not the program this script names (its SHA-256 differs), so it was deleted without running. Run this script again later."
		fi
		chmod 755 "$relay.part" && mv -f "$relay.part" "$relay" || fail "Could not put the program into $dir."
	fi
	fixed=$dir/wasmdroid-relay
	ln -sfn "$name" "$fixed" || fail "Could not link $fixed to the program."
	say "The program is $fixed (checked: its SHA-256 is the one this script names)."

	# The program's arguments: mcp, -origin for a site other than wasmdroid.dev (a test site), -relay-port for a relay on
	# another port than 6001. Claude Code starts the program without this shell's variables, so they must be in the entry.
	set -- "$fixed" mcp
	if [ "$ORIGIN" != https://wasmdroid.dev ]; then
		set -- "$@" -origin "$ORIGIN"
	fi
	if [ "$PORT" != 6001 ]; then
		set -- "$@" -relay-port "$PORT"
	fi
	cmd="$*"
	if command -v claude >/dev/null 2>&1; then
		if claude mcp get wasmdroid >/dev/null 2>&1; then
			say "Claude Code has a wasmdroid entry already: left as it is. It may name another relay port than $PORT; to replace it, run: claude mcp remove --scope user wasmdroid, then run this script again."
		elif claude mcp add --scope user wasmdroid -- "$@" >/dev/null 2>&1; then
			say "Added wasmdroid to Claude Code (user scope): claude mcp add --scope user wasmdroid -- $cmd"
		else
			say "Claude Code did not take the entry; add it yourself with the command below."
		fi
	fi
	say ""
	say "For any other AI client, the MCP server is this command (stdio): $cmd"
	say "Its command is $fixed and its argument is mcp."
	say "Then ask your agent to connect to the link from a phone's AI panel on $ORIGIN."
	if [ "$os" = Darwin ]; then
		say "macOS may ask your terminal app (or your AI client) to find devices on your local network the first time a phone connects: allow it."
	fi
}

main "$@"
