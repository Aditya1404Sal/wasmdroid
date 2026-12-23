#!/bin/sh
# SPDX-License-Identifier: MIT
# Copyright (C) 2026 Aditya Salunkhe
# wasmdroid's local relay, for macOS and Linux. It fetches wasmdroid-relay, one small open-source program (a Wisp
# server, MIT: https://github.com/Aditya1404Sal/wasmdroid/tree/main/relay), into a folder of its own, checks its
# SHA-256 and runs it on this computer only (127.0.0.1), so the phone on wasmdroid.dev reaches the internet through
# your own connection. The relay serves wasmdroid's page only, refuses connections to this computer, to the private
# addresses of your network and to other special ranges (the shared address space 100.64.0.0/10, multicast, reserved),
# carries UDP (the phone's DNS and QUIC), writes no log, and stops on Ctrl+C.
#
#   curl -fsSL https://wasmdroid.dev/relay.sh | sh
#
# Needs nothing but curl; no sudo, nothing outside its folder (delete the folder to remove it). Its only network use is
# the program's download from wasmdroid.dev when the folder does not hold it yet, and the program runs only if it has
# the SHA-256 written below.
# WASMDROID_RELAY_DIR: its folder (default ~/.wasmdroid-relay). WASMDROID_RELAY_PORT: its port (default 6001).
# WASMDROID_RELAY_ORIGIN: the one page origin it serves (default https://wasmdroid.dev). WASMDROID_AGENT=open: your AI
# agent may open phones in new tabs of your browser (agent.sh sets the agent up).

PORT=${WASMDROID_RELAY_PORT:-6001}
ORIGIN=${WASMDROID_RELAY_ORIGIN:-https://wasmdroid.dev}
FROM=https://wasmdroid.dev/relay

# Each system's program and its SHA-256: SHA256SUMS of relay/build.sh, as is (relay.ps1 holds the same lines).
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
	*) fail "The relay runs on macOS and on Linux with a 64-bit Intel, AMD or ARM processor; this computer is $os $arch. On Windows, run in PowerShell: irm https://wasmdroid.dev/relay.ps1 | iex" ;;
	esac
	tool=sha256sum
	[ "$os" != Darwin ] || tool=shasum
	command -v "$tool" >/dev/null 2>&1 || fail "The relay's check needs $tool, which this computer does not have. Install it (on Linux it comes with coreutils or busybox), then run this script again."
	command -v curl >/dev/null 2>&1 || fail "The relay's download needs curl. Install it, then run this script again."

	sum=$(pinned "$name")
	[ -n "$sum" ] || fail "This script names no relay for $name."
	dir=${WASMDROID_RELAY_DIR:-$HOME/.wasmdroid-relay}
	relay=$dir/$name
	if [ "$(sha256 "$relay")" != "$sum" ]; then
		say "Fetching wasmdroid's relay into $dir..."
		mkdir -p "$dir" || fail "Could not make the folder $dir."
		rm -f "$relay.part"
		if ! curl -fsSL --proto '=https' -o "$relay.part" "$FROM/$name"; then
			rm -f "$relay.part"
			fail "The download of the relay failed (see above). Check your internet connection, then run this script again."
		fi
		if [ "$(sha256 "$relay.part")" != "$sum" ]; then
			rm -f "$relay.part"
			fail "The relay from $FROM/$name is not the program this script names (its SHA-256 differs), so it was deleted without running. Run this script again later."
		fi
		chmod 755 "$relay.part" && mv -f "$relay.part" "$relay" || fail "Could not put the relay into $dir."
	fi
	# The fixed name that one line of an AI client's config can name on every computer (agent.sh makes the same link).
	ln -sfn "$name" "$dir/wasmdroid-relay" 2>/dev/null || true
	# WASMDROID_AGENT=open lets an AI agent on this computer open phones in new tabs.
	open=
	if [ "${WASMDROID_AGENT:-}" = open ]; then
		open=-agent-open
	fi
	# The relay itself prints the link, and "The relay stopped." on Ctrl+C.
	exec "$relay" -port "$PORT" -origin "$ORIGIN" ${open:+"$open"} </dev/null
}

main "$@"
