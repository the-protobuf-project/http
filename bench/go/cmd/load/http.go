// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"fmt"
	"io"
	"strconv"
	"sync/atomic"
	"time"
)

// request is a plain HTTP request on a connection that is kept.
var request = []byte("GET /v1/items/one HTTP/1.1\r\nHost: 127.0.0.1\r\nAccept: application/json\r\n\r\n")

// requests sends one request after another, each when the last is answered.
func (cl *client) requests(measuring *atomic.Bool) error {
	for {
		sent := time.Now()
		if _, err := cl.conn.Write(request); err != nil {
			return err
		}
		if err := cl.response(); err != nil {
			return err
		}
		if measuring.Load() {
			cl.latency.record(time.Since(sent))
		}
	}
}

// response reads one response, which must be a 200 with a Content-Length.
func (cl *client) response() error {
	line, err := cl.r.ReadSlice('\n')
	if err != nil {
		return err
	}
	if !bytes.Contains(line, []byte(" 200")) {
		return fmt.Errorf("answered %q", line)
	}
	length := -1
	for {
		line, err = cl.r.ReadSlice('\n')
		if err != nil {
			return err
		}
		if line = bytes.TrimRight(line, "\r\n"); len(line) == 0 {
			break
		}
		if name, value, _ := bytes.Cut(line, []byte(":")); bytes.EqualFold(name, []byte("content-length")) {
			length, _ = strconv.Atoi(string(bytes.TrimSpace(value)))
		}
	}
	if length < 0 {
		return fmt.Errorf("no Content-Length")
	}
	_, err = io.CopyN(io.Discard, cl.r, int64(length))
	return err
}
