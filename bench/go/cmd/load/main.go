// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

// Command load puts one load on one server and prints one line of JSON.
//
// It is closed-loop for echo (a connection sends its next message when one comes
// back) and a listener for the feed. The server's memory and CPU time are read
// from ps, so the client's own cost is never counted as the server's.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

type config struct {
	port, ports, pid int
	conns, calls     int
	window, size     int
	wire, scenario   string
	warm, measure    time.Duration
}

func main() {
	var c config
	flag.IntVar(&c.port, "port", 9100, "First port of the server.")
	flag.IntVar(&c.ports, "ports", 1, "Ports of the server.")
	flag.IntVar(&c.pid, "pid", 0, "Process of the server.")
	flag.IntVar(&c.conns, "conns", 100, "Connections.")
	flag.IntVar(&c.calls, "calls", 1, "Calls on each connection (channels only).")
	flag.IntVar(&c.window, "window", 1, "Messages in flight in each call (echo).")
	flag.IntVar(&c.size, "size", 96, "Filler bytes of a message.")
	flag.StringVar(&c.wire, "wire", "gateway", "plain, gateway or channels: what a message looks like.")
	flag.StringVar(&c.scenario, "scenario", "echo", "echo, feed or http.")
	flag.DurationVar(&c.warm, "warm", 2*time.Second, "Time before measuring.")
	flag.DurationVar(&c.measure, "measure", 8*time.Second, "Time measured.")
	flag.Parse()
	if err := run(c); err != nil {
		fmt.Fprintln(os.Stderr, "load:", err)
		os.Exit(1)
	}
}

func run(c config) error {
	before := usage(c.pid)
	clients := make([]*client, c.conns)
	var dead atomic.Int64
	var lastErr atomic.Value
	var wg sync.WaitGroup
	slots := make(chan struct{}, 64) // macOS keeps at most 128 connections waiting.
	started := time.Now()
	for i := range clients {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			cl, err := dial(c, i)
			for try := 0; err != nil && try < 20; try++ { // A full accept queue resets.
				time.Sleep(50 * time.Millisecond)
				cl, err = dial(c, i)
			}
			if err != nil {
				dead.Add(1)
				lastErr.Store(err.Error())
				return
			}
			clients[i] = cl
		})
	}
	wg.Wait()
	connected := time.Since(started)
	if n := dead.Load(); n > 0 {
		return fmt.Errorf("%d of %d connections failed: %v", n, c.conns, lastErr.Load())
	}

	var measuring atomic.Bool
	for _, cl := range clients {
		go func() {
			if err := cl.run(&measuring); err != nil {
				dead.Add(1)
				lastErr.Store(err.Error())
			}
		}()
	}
	time.Sleep(c.warm)
	atStart := usage(c.pid)
	begin := time.Now()
	measuring.Store(true)
	time.Sleep(c.measure)
	measuring.Store(false)
	took := time.Since(begin)
	atEnd := usage(c.pid)

	var total histogram
	for _, cl := range clients {
		total.add(&cl.latency)
	}
	cpu := atEnd.cpu - atStart.cpu
	out := map[string]any{
		"scenario": c.scenario, "wire": c.wire, "conns": c.conns, "calls": c.conns * c.calls,
		"connect_per_s": int(float64(c.conns) / connected.Seconds()),
		"msgs_per_s":    int(float64(total.count()) / took.Seconds()),
		"p50_us":        total.quantile(0.50).Microseconds(),
		"p99_us":        total.quantile(0.99).Microseconds(),
		"p999_us":       total.quantile(0.999).Microseconds(),
		"rss_mb":        atEnd.rss >> 20,
		"kb_per_conn":   float64((atEnd.rss-before.rss)>>7) / 8 / float64(c.conns),
		"cpu_cores":     float64(int(cpu.Seconds()/took.Seconds()*100)) / 100,
		"lost":          dead.Load(),
	}
	if total.count() > 0 {
		out["cpu_us_per_msg"] = float64(int(cpu.Seconds()*1e8/float64(total.count()))) / 100
	}
	if dead.Load() > 0 {
		out["error"] = lastErr.Load()
	}
	return json.NewEncoder(os.Stdout).Encode(out)
}
