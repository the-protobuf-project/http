// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

// Command server is the Go side of the benchmark: the gateway, or the same two
// endpoints written straight on gorilla/websocket, which is what a team without
// the gateway would write.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"time"
)

func main() {
	mode := flag.String("mode", "gateway", "gateway or gorilla")
	port := flag.Int("port", 9100, "First port.")
	ports := flag.Int("ports", 1, "How many ports to listen on, so one client address can hold more connections than it has ports.")
	every := flag.Duration("broadcast", time.Second, "How often the feed sends a message to every subscriber.")
	flag.Parse()

	feed := newHub()
	go feed.run(*every)
	var handler http.Handler
	switch *mode {
	case "gateway":
		handler = gateway(feed)
	case "gorilla":
		handler = gorillaServer(feed)
	default:
		log.Fatalf("unknown mode %q", *mode)
	}

	failed := make(chan error)
	for i := range *ports {
		go func() { failed <- http.ListenAndServe(fmt.Sprintf("127.0.0.1:%d", *port+i), handler) }()
	}
	log.Fatal(<-failed)
}
