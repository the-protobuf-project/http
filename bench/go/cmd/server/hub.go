// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// padding brings a message to about 128 bytes.
var padding = strings.Repeat("x", 96)

// item is the body of the plain HTTP request.
func item(name string) []byte {
	return []byte(`{"name":"` + name + `","p":"` + padding + `"}`)
}

// hub broadcasts one message to every subscriber. A subscriber that is behind
// misses it, so one slow client holds nobody up; both servers share this.
type hub struct {
	mu   sync.RWMutex
	subs map[chan []byte]struct{}
}

func newHub() *hub { return &hub{subs: map[chan []byte]struct{}{}} }

func (h *hub) join() (chan []byte, func()) {
	c := make(chan []byte, 4)
	h.mu.Lock()
	h.subs[c] = struct{}{}
	h.mu.Unlock()
	return c, func() {
		h.mu.Lock()
		delete(h.subs, c)
		h.mu.Unlock()
	}
}

func (h *hub) run(every time.Duration) {
	for range time.Tick(every) {
		message := fmt.Appendf(nil, `{"t":%d,"p":"%s"}`, time.Now().UnixNano(), padding)
		h.mu.RLock()
		for c := range h.subs {
			select {
			case c <- message:
			default:
			}
		}
		h.mu.RUnlock()
	}
}
