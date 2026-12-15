#!/bin/sh
# SPDX-License-Identifier: MIT
# Copyright (C) 2026 Aditya Salunkhe
# Copyright (C) 2026 Daniel Georg
# The local relay of ivishell.dev, for macOS and Linux: wasmdroid's relay.sh with another program name, port and site.
# It fetches aaos-relay, one small open-source program (MIT, https://github.com/passenger6/ivishell-relay), into a
# folder of its own, checks its SHA-256 and runs it on this computer only (127.0.0.1), so that the car in the page
# reaches the internet through your own connection and adb on this computer reaches the car. The relay serves the
# page's site only, its adb port takes connections of this computer only, its internet refuses
# connections to this computer, to the private addresses of your network and to other special ranges (the shared
# address space 100.64.0.0/10, multicast, reserved), carries UDP, writes no log, and stops on Ctrl+C.
#
#   curl -fsSL https://github.com/passenger6/ivishell-relay/releases/latest/download/relay.sh | sh
#   curl -fsSL https://github.com/passenger6/ivishell-relay/releases/latest/download/relay.sh | sh -s adb         (or internet: one of the two only)
#
# Needs nothing but curl; no sudo, nothing outside its folder (delete the folder to remove it). Its only network use is
# the program's download from this repository's release when the folder does not hold it yet, and the program runs
# only if it has the SHA-256 written below.
# AAOS_RELAY_DIR: its folder (default ~/.aaos-relay). AAOS_RELAY_PORT: its port (default 6002).
# AAOS_RELAY_ORIGIN: the one page origin it serves (default the site's). AAOS_RELAY_SERVE: what it gives the car,
# internet, adb or both (internet,adb, the default; the script's arguments say the same). AAOS_RELAY_ADB_PORT: the adb
# port (default the first free of 5555, 5557 ... 5585).

PORT=${AAOS_RELAY_PORT:-6002}
SERVE=${AAOS_RELAY_SERVE:-internet,adb}
ADB_PORT=${AAOS_RELAY_ADB_PORT:-}
ORIGIN=${AAOS_RELAY_ORIGIN:-https://ivishell.dev}
FROM=https://github.com/passenger6/ivishell-relay/releases/download/v1.0.0

# Each system's program and its SHA-256: SHA256SUMS of build.sh, as is (relay.ps1 holds the same lines).
SUMS='
29a65bbb62f83886e208355b4b20bfa605a32d1c2539f063790c091368598875  aaos-relay-darwin-amd64
058c2bf2d8f74deca0464201fd0a35c9c6af0921ab2e1185a2b2994aafecd8a9  aaos-relay-darwin-arm64
a66bfa8cde0318af4e00c7c470256a8aa23009067a112714eeebad42c27bd788  aaos-relay-linux-amd64
a5f1232968a7127e9335416f4a08a81b0158412ddd6a0bd030ce4b32b1ce8705  aaos-relay-linux-arm64
a1adef7c463ca3e61281f24ffdea8a6fb0686b568f74eef305b3d679f09c3e73  aaos-relay-windows-amd64.exe
5403fa3d0fced4f13b75703583be8b69c2eac886c266f764fd5e270c12fda881  aaos-relay-windows-arm64.exe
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
	'' | 0* | *[!0-9]* | ??????*) fail "AAOS_RELAY_PORT=$PORT: give a port number from 1 to 65535." ;;
	esac
	[ "$PORT" -le 65535 ] || fail "AAOS_RELAY_PORT=$PORT: give a port number from 1 to 65535."
	if [ -n "$ADB_PORT" ]; then
		case $ADB_PORT in
		0* | *[!0-9]* | ??????*) fail "AAOS_RELAY_ADB_PORT=$ADB_PORT: give a port number from 1 to 65535." ;;
		esac
		[ "$ADB_PORT" -le 65535 ] || fail "AAOS_RELAY_ADB_PORT=$ADB_PORT: give a port number from 1 to 65535."
	fi
	# The arguments (sh -s adb) say what it gives the car, in place of AAOS_RELAY_SERVE.
	if [ $# -gt 0 ]; then
		SERVE=$(printf '%s,' "$@")
		SERVE=${SERVE%,}
	fi
	case ,$SERVE, in
	,internet,adb, | ,adb,internet, | ,internet, | ,adb,) ;;
	*) fail "$SERVE: give internet, adb, or both (internet,adb)." ;;
	esac

	os=$(uname -s)
	arch=$(uname -m)
	case $os/$arch in
	Darwin/arm64) name=aaos-relay-darwin-arm64 ;;
	Darwin/x86_64) name=aaos-relay-darwin-amd64 ;;
	Linux/x86_64) name=aaos-relay-linux-amd64 ;;
	Linux/aarch64 | Linux/arm64) name=aaos-relay-linux-arm64 ;;
	*) fail "The relay runs on macOS and on Linux with a 64-bit Intel, AMD or ARM processor; this computer is $os $arch. On Windows, run in PowerShell: irm https://github.com/passenger6/ivishell-relay/releases/latest/download/relay.ps1 | iex" ;;
	esac
	tool=sha256sum
	[ "$os" != Darwin ] || tool=shasum
	command -v "$tool" >/dev/null 2>&1 || fail "The relay's check needs $tool, which this computer does not have. Install it (on Linux it comes with coreutils or busybox), then run this script again."
	command -v curl >/dev/null 2>&1 || fail "The relay's download needs curl. Install it, then run this script again."

	sum=$(pinned "$name")
	[ -n "$sum" ] || fail "This script names no relay for $name."
	dir=${AAOS_RELAY_DIR:-$HOME/.aaos-relay}
	relay=$dir/$name
	if [ "$(sha256 "$relay")" != "$sum" ]; then
		say "Fetching the relay into $dir..."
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
	# The relay itself prints the link, and "The relay stopped." on Ctrl+C.
	exec "$relay" -port "$PORT" -origin "$ORIGIN" -serve "$SERVE" -adb-port "${ADB_PORT:-0}" </dev/null
}

main "$@"
