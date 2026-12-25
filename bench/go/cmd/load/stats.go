// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"math/bits"
	"os/exec"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// histogram counts latencies in buckets of a sixteenth of a power of two, so a
// quantile is right to about 6%. One goroutine writes; the end reads.
type histogram struct {
	buckets [64 * 16]atomic.Uint32
}

func (h *histogram) record(d time.Duration) {
	n := uint64(max(d, 16))
	exp := bits.Len64(n) - 1
	h.buckets[exp<<4|int(n>>(exp-4)&15)].Add(1)
}

func (h *histogram) add(o *histogram) {
	for i := range h.buckets {
		h.buckets[i].Add(o.buckets[i].Load())
	}
}

func (h *histogram) count() (n uint64) {
	for i := range h.buckets {
		n += uint64(h.buckets[i].Load())
	}
	return n
}

func (h *histogram) quantile(q float64) time.Duration {
	want := uint64(q * float64(h.count()))
	var seen uint64
	for i := range h.buckets {
		if seen += uint64(h.buckets[i].Load()); seen > want {
			exp := i >> 4
			return time.Duration((16 + uint64(i&15)) << max(exp-4, 0))
		}
	}
	return 0
}

type used struct {
	rss int64
	cpu time.Duration
}

// usage is the resident memory and the CPU time of a process, from ps.
func usage(pid int) (u used) {
	out, err := exec.Command("ps", "-o", "rss=,time=", "-p", strconv.Itoa(pid)).Output()
	fields := strings.Fields(string(out))
	if err != nil || len(fields) != 2 {
		return u
	}
	kb, _ := strconv.ParseInt(fields[0], 10, 64)
	u.rss = kb << 10
	seconds := 0.0
	for _, part := range strings.Split(fields[1], ":") {
		n, _ := strconv.ParseFloat(part, 64)
		seconds = seconds*60 + n
	}
	u.cpu = time.Duration(seconds * float64(time.Second))
	return u
}
