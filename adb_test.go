// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// adbRelay is a relay with adb on a free port of 127.0.0.1; it returns its server and the adb port's address.
func adbRelay(t *testing.T, r *Relay) (*httptest.Server, string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	r.Origin, r.Adb, r.AdbPort = page, &adbHub{}, ln.Addr().(*net.TCPAddr).Port
	go r.Adb.serve(ln)
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return srv, ln.Addr().String()
}

func dialPath(t *testing.T, srv *httptest.Server, path string) (*websocket.Conn, context.Context) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+path, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {page}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.CloseNow() })
	return c, ctx
}

// waiting is how many page WebSockets wait on the hub.
func waiting(h *adbHub) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.waiting)
}

func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal(what)
		}
	}
}

// An adb client's connection takes the waiting page's WebSocket: bytes go both ways, and its close closes the page's.
func TestAdbPipe(t *testing.T) {
	r := &Relay{}
	srv, addr := adbRelay(t, r)
	ws, ctx := dialPath(t, srv, "/adb")
	until(t, "the page does not wait", func() bool { return waiting(r.Adb) == 1 })
	tcp, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer tcp.Close()
	tcp.Write([]byte("CNXN"))
	if typ, m, err := ws.Read(ctx); err != nil || typ != websocket.MessageBinary || string(m) != "CNXN" {
		t.Fatalf("the page read %v %q %v", typ, m, err)
	}
	if err := ws.Write(ctx, websocket.MessageBinary, []byte("AUTH")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4)
	tcp.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.ReadFull(tcp, buf); err != nil || string(buf) != "AUTH" {
		t.Fatalf("adb read %q %v", buf, err)
	}
	if waiting(r.Adb) != 0 {
		t.Fatal("the taken WebSocket still waits")
	}
	tcp.Close()
	if _, _, err := ws.Read(ctx); websocket.CloseStatus(err) != websocket.StatusNormalClosure {
		t.Fatalf("the page's WebSocket after adb left: %v", err)
	}
}

// The page's close ends the adb connection, after what it sent before.
func TestAdbPageCloses(t *testing.T) {
	r := &Relay{}
	srv, addr := adbRelay(t, r)
	ws, ctx := dialPath(t, srv, "/adb")
	until(t, "the page does not wait", func() bool { return waiting(r.Adb) == 1 })
	tcp, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer tcp.Close()
	tcp.Write([]byte("x"))
	if _, _, err := ws.Read(ctx); err != nil {
		t.Fatal(err)
	}
	ws.Write(ctx, websocket.MessageBinary, []byte("last"))
	ws.Close(websocket.StatusNormalClosure, "")
	tcp.SetReadDeadline(time.Now().Add(5 * time.Second))
	got, err := io.ReadAll(tcp)
	if err != nil || string(got) != "last" {
		t.Fatalf("adb read %q %v, want the last bytes, then the end", got, err)
	}
}

// With no page waiting a connection is closed at once; a page that left no longer waits.
func TestAdbNoPage(t *testing.T) {
	r := &Relay{}
	srv, addr := adbRelay(t, r)
	ws, _ := dialPath(t, srv, "/adb")
	until(t, "the page does not wait", func() bool { return waiting(r.Adb) == 1 })
	ws.Close(websocket.StatusNormalClosure, "")
	until(t, "the page that left still waits", func() bool { return waiting(r.Adb) == 0 })
	tcp, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer tcp.Close()
	tcp.SetReadDeadline(time.Now().Add(5 * time.Second))
	if n, err := tcp.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("read %d %v, want the end", n, err)
	}
}

// Two adb connections take two waiting pages, the oldest first.
func TestAdbOldestFirst(t *testing.T) {
	r := &Relay{}
	srv, addr := adbRelay(t, r)
	first, ctx := dialPath(t, srv, "/adb")
	until(t, "the first page does not wait", func() bool { return waiting(r.Adb) == 1 })
	second, _ := dialPath(t, srv, "/adb")
	until(t, "the second page does not wait", func() bool { return waiting(r.Adb) == 2 })
	for i, ws := range []*websocket.Conn{first, second} {
		tcp, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		defer tcp.Close()
		tcp.Write([]byte{byte('a' + i)})
		if _, m, err := ws.Read(ctx); err != nil || string(m) != string(rune('a'+i)) {
			t.Fatalf("page %d read %q %v", i, m, err)
		}
	}
}

// /info says what the relay gives; /adb and / answer only when it gives them; the Origin rule holds for all.
func TestInfoAndPaths(t *testing.T) {
	read := func(srv *httptest.Server) map[string]any {
		ws, ctx := dialPath(t, srv, "/info")
		typ, m, err := ws.Read(ctx)
		if err != nil || typ != websocket.MessageText {
			t.Fatalf("/info: %v %v", typ, err)
		}
		var v map[string]any
		if err := json.Unmarshal(m, &v); err != nil {
			t.Fatal(err)
		}
		if _, _, err := ws.Read(ctx); websocket.CloseStatus(err) != websocket.StatusNormalClosure {
			t.Fatalf("/info then: %v", err)
		}
		return v
	}
	both, _ := adbRelay(t, &Relay{})
	if v := read(both); v["internet"] != true || v["adb"].(float64) == 0 {
		t.Errorf("both: %v", v)
	}
	adbOnly, _ := adbRelay(t, &Relay{NoInternet: true})
	if v := read(adbOnly); v["internet"] != false || v["adb"].(float64) == 0 {
		t.Errorf("adb only: %v", v)
	}
	internetOnly := relayServer(t, loopbackOnly)
	if v := read(internetOnly); v["internet"] != true || v["adb"].(float64) != 0 {
		t.Errorf("internet only: %v", v)
	}
	status := func(srv *httptest.Server, path, origin string) int {
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		for k, v := range map[string]string{"Connection": "Upgrade", "Upgrade": "websocket", "Sec-WebSocket-Version": "13", "Sec-WebSocket-Key": "dGhlIHNhbXBsZSBub25jZQ==", "Origin": origin} {
			req.Header.Set(k, v)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	for _, c := range []struct {
		srv          *httptest.Server
		path, origin string
		want         int
	}{
		{adbOnly, "/", page, http.StatusNotFound},
		{adbOnly, "/adb", page, http.StatusSwitchingProtocols},
		{internetOnly, "/adb", page, http.StatusNotFound},
		{both, "/adb", "https://evil.example", http.StatusForbidden},
		{both, "/info", "https://evil.example", http.StatusForbidden},
	} {
		if got := status(c.srv, c.path, c.origin); got != c.want {
			t.Errorf("%s from %s: %d, want %d", c.path, c.origin, got, c.want)
		}
	}
}

// Without a port given, the first free one of the list.
func TestListenAdbTakesTheNextFree(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	free, _ := net.Listen("tcp", "127.0.0.1:0")
	port := free.Addr().(*net.TCPAddr).Port
	free.Close()
	ln, err := listenAdb([]int{taken.Addr().(*net.TCPAddr).Port, port})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if got := ln.Addr().(*net.TCPAddr).Port; got != port {
		t.Fatalf("port %d, want %d", got, port)
	}
	if _, err := listenAdb([]int{taken.Addr().(*net.TCPAddr).Port}); err == nil {
		t.Fatal("a taken port listened")
	}
	if p := adbPorts(); p[0] != 5555 || p[len(p)-1] != 5585 || len(p) != 16 {
		t.Fatalf("adb ports %v", p)
	}
}
