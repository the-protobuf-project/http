// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"net/http"

	"github.com/gorilla/websocket"
)

// gorillaServer is the baseline: no routing table, no status, no flow control,
// no pings, no limits.
func gorillaServer(feed *hub) http.Handler {
	upgrader := websocket.Upgrader{}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/items/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(item("items/" + r.PathValue("id")))
	})
	mux.HandleFunc("/v1/echo", func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			kind, message, err := conn.ReadMessage()
			if err != nil {
				return
			}
			if err := conn.WriteMessage(kind, message); err != nil {
				return
			}
		}
	})
	mux.HandleFunc("/v1/feed:watch", func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		messages, leave := feed.join()
		defer leave()
		gone := make(chan struct{})
		go func() { // Reads, so a Close or a lost connection is seen.
			defer close(gone)
			for {
				if _, _, err := conn.ReadMessage(); err != nil {
					return
				}
			}
		}()
		for {
			select {
			case message := <-messages:
				if err := conn.WriteMessage(websocket.TextMessage, message); err != nil {
					return
				}
			case <-gone:
				return
			}
		}
	})
	return mux
}
