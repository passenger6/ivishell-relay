// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

import (
	"bytes"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// What it prints, for a site's origin and the default port.
func TestPrintsThreeLinesThenStoppedOnSignal(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	var out syncBuffer
	sig := make(chan os.Signal, 1)
	code := make(chan int, 1)
	adbLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	adbPort := adbLn.Addr().(*net.TCPAddr).Port
	go func() {
		code <- run(ln, adbLn, &out, &Relay{Origin: normalizeOrigin("https://aaos.example/")}, defaultPort, sig)
	}()
	want := "Your relay runs on this computer.\n" +
		"Open this link to use it: https://aaos.example/?wisp=ws://127.0.0.1:6002/\n" +
		"It gives the car the internet and adb.\n" +
		"adb, while the car runs in the page: adb connect 127.0.0.1:" + strconv.Itoa(adbPort) + "\n" +
		"Chrome may ask to let the page reach devices on your local network: allow it. Press Ctrl+C to stop the relay.\n"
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
	// The adb port too.
	if again, err = net.Listen("tcp", adbLn.Addr().String()); err != nil {
		t.Fatalf("the adb port stayed taken: %v", err)
	}
	again.Close()
}

// Only the internet: no adb line.
func TestPrintsInternetOnly(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var out syncBuffer
	sig := make(chan os.Signal, 1)
	code := make(chan int, 1)
	go func() { code <- run(ln, nil, &out, &Relay{Origin: "https://aaos.example"}, 6002, sig) }()
	for deadline := time.Now().Add(5 * time.Second); !strings.Contains(out.String(), "Ctrl+C"); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("printed %q", out.String())
		}
	}
	sig <- os.Interrupt
	<-code
	if got := out.String(); !strings.Contains(got, "It gives the car the internet.\n") || strings.Contains(got, "adb") {
		t.Fatalf("printed %q", got)
	}
}

func TestParseServe(t *testing.T) {
	for in, want := range map[string][3]bool{
		"internet,adb": {true, true, true}, "adb,internet": {true, true, true}, "adb": {false, true, true},
		"internet": {true, false, true}, " adb , internet ": {true, true, true},
		"": {}, "wifi": {}, "adb,": {}, "internet adb": {},
	} {
		if i, a, ok := parseServe(in); [3]bool{i, a, ok} != want {
			t.Errorf("%q: %v %v %v, want %v", in, i, a, ok, want)
		}
	}
}

func TestNormalizeOrigin(t *testing.T) {
	for in, want := range map[string]string{
		"": "", " ": "", "/": "",
		"https://aaos.example": "https://aaos.example", " HTTPS://Test.AAOS.example/ ": "https://test.aaos.example",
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
	if got := inUseText(6002, "https://aaos.example", "darwin"); got != "Port 6002 on this computer is in use: is the relay already running in another window? Stop what uses the port, or choose another one: curl -fsSL https://aaos.example/relay.sh | AAOS_RELAY_PORT=6003 sh" {
		t.Errorf("unix: %q", got)
	}
	if got := inUseText(6002, "https://aaos.example", "windows"); got != "Port 6002 on this computer is in use: is the relay already running in another window? Stop what uses the port, or choose another one: $env:AAOS_RELAY_PORT = '6003'; irm https://aaos.example/relay.ps1 | iex" {
		t.Errorf("windows: %q", got)
	}
}

func TestLicenses(t *testing.T) {
	for _, s := range []string{"MIT", "github.com/coder/websocket (ISC)", "Copyright (c) 2025 Coder", "Copyright 2009 The Go Authors."} {
		if !strings.Contains(licenses, s) {
			t.Errorf("LICENSES.md lacks %q", s)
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
