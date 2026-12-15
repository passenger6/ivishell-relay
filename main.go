// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

// aaos-relay is the AAOS page's local relay, wasmdroid's relay (wasmdroid-relay) under another name and port, with adb:
// on 127.0.0.1 it takes WebSockets from one page origin only. It gives the car the internet (a Wisp v1 server that
// refuses connections to this computer, its networks and the special address ranges, policy.go) and adb (a TCP port
// for adb on this computer, adb.go). relay.sh and relay.ps1 fetch it, check its SHA-256 and run it.
//
//	aaos-relay -origin https://<the site> [-port 6002] [-serve internet,adb] [-adb-port 5555]
//
// Exit status: 128 + the signal's number after Ctrl+C or TERM, 3 when the port is in use, 1 or 2 for other failures.
package main

import (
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
)

const (
	defaultPort = 6002
	exitInUse   = 3
)

// What it prints once it listens.
const (
	sayRuns    = "Your relay runs on this computer."
	sayLink    = "Open this link to use it: %s/?wisp=ws://127.0.0.1:%d/"
	sayGives   = "It gives the car %s."
	sayAdb     = "adb, while the car runs in the page: adb connect 127.0.0.1:%d"
	sayAllow   = "Chrome may ask to let the page reach devices on your local network: allow it. Press Ctrl+C to stop the relay."
	sayStopped = "The relay stopped."
)

// When the port is taken: the command that starts it on another port, from the page's own site.
const (
	sayInUse     = "Port %d on this computer is in use: is the relay already running in another window? Stop what uses the port, or choose another one: %s"
	retryUnix    = "curl -fsSL %s/relay.sh | AAOS_RELAY_PORT=6003 sh"
	retryWindows = "$env:AAOS_RELAY_PORT = '6003'; irm %s/relay.ps1 | iex"
)

//go:embed LICENSES.md
var licenses string

func main() {
	port := flag.Int("port", defaultPort, "the port on 127.0.0.1 (1 to 65535)")
	origin := flag.String("origin", "", "the one page origin whose WebSockets it takes (required)")
	serve := flag.String("serve", "internet,adb", "what it gives the car: internet, adb, or both (internet,adb)")
	adbPort := flag.Int("adb-port", 0, "the adb port on 127.0.0.1 (default the first free of 5555, 5557 ... 5585)")
	showLicenses := flag.Bool("licenses", false, "print the licenses of the relay and of the code built into it")
	flag.Parse()
	if *showLicenses {
		fmt.Print(licenses)
		return
	}
	if flag.NArg() > 0 || *port < 1 || *port > 65535 || *adbPort < 0 || *adbPort > 65535 {
		fmt.Fprintln(os.Stderr, "aaos-relay: give -port and -adb-port a number from 1 to 65535 (and no other arguments).")
		os.Exit(2)
	}
	internet, adb, ok := parseServe(*serve)
	if !ok {
		fmt.Fprintf(os.Stderr, "aaos-relay: -serve %s: give internet, adb, or both (internet,adb).\n", *serve)
		os.Exit(2)
	}
	o := normalizeOrigin(*origin)
	if o == "" {
		fmt.Fprintln(os.Stderr, "aaos-relay: give -origin, the page's origin (such as https://example.com).")
		os.Exit(2)
	}
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(*port)))
	if err != nil {
		if addrInUse(err) {
			fmt.Fprintln(os.Stderr, inUseText(*port, o, runtime.GOOS))
			os.Exit(exitInUse)
		}
		fmt.Fprintf(os.Stderr, "The relay could not listen on 127.0.0.1:%d: %v\n", *port, err)
		os.Exit(1)
	}
	var adbLn net.Listener
	if adb {
		ports := adbPorts()
		if *adbPort > 0 {
			ports = []int{*adbPort}
		}
		if adbLn, err = listenAdb(ports); err != nil {
			fmt.Fprintf(os.Stderr, "adb: no port of %v on this computer is free (%v).\n", ports, err)
			if !internet {
				os.Exit(exitInUse)
			}
		}
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	os.Exit(run(ln, adbLn, os.Stdout, &Relay{Origin: o, NoInternet: !internet}, *port, sig))
}

// parseServe reads -serve: internet, adb, or both, in either order.
func parseServe(s string) (internet, adb, ok bool) {
	for _, w := range strings.Split(s, ",") {
		switch strings.TrimSpace(w) {
		case "internet":
			internet = true
		case "adb":
			adb = true
		default:
			return false, false, false
		}
	}
	return internet, adb, true
}

// run serves on ln, and adb's connections on adbLn (nil for none), until a signal comes, then prints sayStopped; it
// returns the exit status.
func run(ln, adbLn net.Listener, out io.Writer, r *Relay, port int, sig <-chan os.Signal) int {
	if adbLn != nil {
		r.Adb, r.AdbPort = &adbHub{}, adbLn.Addr().(*net.TCPAddr).Port
		go r.Adb.serve(adbLn)
		defer adbLn.Close()
	}
	// No log: the server's own error lines could name addresses.
	srv := &http.Server{Handler: r, ReadHeaderTimeout: 10 * time.Second, ErrorLog: log.New(io.Discard, "", 0)}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	gives := map[[2]bool]string{{true, true}: "the internet and adb", {true, false}: "the internet", {false, true}: "adb", {false, false}: "nothing"}
	fmt.Fprintf(out, "%s\n"+sayLink+"\n"+sayGives+"\n", sayRuns, r.Origin, port, gives[[2]bool{!r.NoInternet, r.Adb != nil}])
	if r.Adb != nil {
		fmt.Fprintf(out, sayAdb+"\n", r.AdbPort)
	}
	fmt.Fprintln(out, sayAllow)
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

// normalizeOrigin takes an origin as a browser sends it: lower case, no trailing /.
func normalizeOrigin(s string) string {
	return strings.ToLower(strings.TrimRight(strings.TrimSpace(s), "/"))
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
