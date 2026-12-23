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
bc349d6ef477d0faa7f5b6c6aea378a8b24c97aab2f9e91614dfb2750c7caa12  wasmdroid-relay-darwin-amd64
a0c07aff1a347c35f9ebd729e6590c06a48d7c18f735d459808b37b73513e3fd  wasmdroid-relay-darwin-arm64
9352324b923f0b0b2dfda0c390510406c2ab5f2072dbcd4a594decce6adf52e0  wasmdroid-relay-linux-amd64
842ff59c71a2a0a98bf8972505affbbfcba3656983a195e029a1def61b039b34  wasmdroid-relay-linux-arm64
45a47e304d98869448b9aad4159908b7bed37aabeafcd36e891a74d40e876de4  wasmdroid-relay-windows-amd64.exe
22fb4deca6bd35678225513c0576643db33d0fedc7959801400526e0f730cff8  wasmdroid-relay-windows-arm64.exe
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
