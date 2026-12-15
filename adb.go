// SPDX-License-Identifier: MIT

package main

// adb from this computer: the relay listens on a TCP port of 127.0.0.1 and the page keeps one WebSocket waiting on
// /adb. A TCP connection (an adb client, or the adb server looking for emulators) takes the oldest waiting WebSocket
// and the bytes go both ways unchanged: the page connects them to the guest's adbd. A connection that finds no page
// waiting (no car runs) is closed at once.

import (
	"context"
	"errors"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// The adb ports tried when none is given: 5555, the port of adb over TCP, and the next odd ones up to 5585, where
// the adb server also looks for emulators by itself.
func adbPorts() []int {
	var p []int
	for port := 5555; port <= 5585; port += 2 {
		p = append(p, port)
	}
	return p
}

// listenAdb listens on the first of ports that is free on 127.0.0.1; the error is the last port's.
func listenAdb(ports []int) (net.Listener, error) {
	var err error
	for _, port := range ports {
		var ln net.Listener
		if ln, err = net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port))); err == nil {
			return ln, nil
		}
	}
	return nil, err
}

// adbHub pairs the TCP connections of the adb port with the page's waiting WebSockets, the oldest first.
type adbHub struct {
	mu sync.Mutex
	// guarded by mu
	waiting []chan net.Conn
}

func (h *adbHub) add(w chan net.Conn) {
	h.mu.Lock()
	h.waiting = append(h.waiting, w)
	h.mu.Unlock()
}

// remove takes w out of the queue: false when a connection has taken it first.
func (h *adbHub) remove(w chan net.Conn) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i, x := range h.waiting {
		if x == w {
			h.waiting = append(h.waiting[:i], h.waiting[i+1:]...)
			return true
		}
	}
	return false
}

func (h *adbHub) take() chan net.Conn {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.waiting) == 0 {
		return nil
	}
	w := h.waiting[0]
	h.waiting = h.waiting[1:]
	return w
}

// serve gives each connection on ln to the oldest waiting page, until ln is closed.
func (h *adbHub) serve(ln net.Listener) {
	for {
		c, err := ln.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			// Such as too many open files: the next one may be accepted.
			time.Sleep(100 * time.Millisecond)
			continue
		}
		if w := h.take(); w != nil {
			w <- c
		} else {
			c.Close()
		}
	}
}

// pipe waits with the page's WebSocket c for a connection of the adb port and carries the bytes both ways until one
// side ends; then the other ends too.
func (h *adbHub) pipe(c *websocket.Conn) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	in, gone := make(chan []byte, queueSize), make(chan struct{})
	go func() {
		defer close(gone)
		for {
			_, b, err := c.Read(ctx)
			if err != nil {
				return
			}
			select {
			case in <- b:
			case <-ctx.Done():
				return
			}
		}
	}()
	w := make(chan net.Conn, 1)
	h.add(w)
	var tcp net.Conn
	select {
	case tcp = <-w:
	case <-gone:
		if h.remove(w) {
			return
		}
		tcp = <-w
	}
	defer tcp.Close()
	go func() {
		defer cancel()
		buf := make([]byte, readSize)
		for {
			n, err := tcp.Read(buf)
			if n > 0 && c.Write(ctx, websocket.MessageBinary, buf[:n]) != nil {
				return
			}
			if err != nil {
				c.Close(websocket.StatusNormalClosure, "")
				return
			}
		}
	}()
	for {
		select {
		case b := <-in:
			if _, err := tcp.Write(b); err != nil {
				return
			}
		case <-gone:
			// What the page sent before it closed still goes to adb.
			for {
				select {
				case b := <-in:
					if _, err := tcp.Write(b); err != nil {
						return
					}
				default:
					return
				}
			}
		case <-ctx.Done():
			return
		}
	}
}
