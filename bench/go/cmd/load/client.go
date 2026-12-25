// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// client is one connection. It does as little as it can: no reflection, no
// JSON, and a mask of zero, which is legal and costs the server the same.
type client struct {
	c       config
	conn    net.Conn
	r       *bufio.Reader
	w       *bufio.Writer
	pad     string
	latency histogram
	scratch []byte
}

func dial(c config, i int) (*client, error) {
	conn, err := connect(c, i)
	if err != nil {
		return nil, err
	}
	cl := &client{c: c, conn: conn, r: bufio.NewReaderSize(conn, 4096), w: bufio.NewWriterSize(conn, 4096), pad: strings.Repeat("x", c.size)}
	if c.scenario == "http" {
		return cl, nil
	}
	path, protocol := c.path(), ""
	if c.wire == "channels" {
		path, protocol = "/v1/channels", "Sec-WebSocket-Protocol: transcode.v1.channels.json\r\n"
	}
	fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: 127.0.0.1\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n%s\r\n", path, protocol)
	res, err := http.ReadResponse(cl.r, nil)
	if err != nil {
		conn.Close()
		return nil, err
	}
	if res.StatusCode != http.StatusSwitchingProtocols {
		return nil, fmt.Errorf("status %d", res.StatusCode)
	}
	return cl, nil
}

func (c config) path() string {
	if c.scenario == "echo" {
		return "/v1/echo"
	}
	return "/v1/feed:watch"
}

// run opens the calls, fills their windows, and answers each echo with the next
// message until the connection ends.
func (cl *client) run(measuring *atomic.Bool) error {
	if cl.c.scenario == "http" {
		return cl.requests(measuring)
	}
	for call := 1; call <= cl.c.calls; call++ {
		if cl.c.wire == "channels" {
			cl.frame(1, fmt.Appendf(nil, `{"channel":%d,"open":{"path":"%s","credit":2147483647}}`, call, cl.c.path()))
		}
		for range cl.c.window {
			if cl.c.scenario == "echo" {
				cl.message(call)
			}
		}
	}
	for {
		if cl.r.Buffered() == 0 {
			if err := cl.w.Flush(); err != nil {
				return err
			}
		}
		op, payload, err := cl.read()
		if err != nil {
			return err
		}
		switch op {
		case 8:
			return fmt.Errorf("closed: %q", payload)
		case 9:
			cl.frame(10, payload)
			continue
		case 10:
			continue
		}
		sent, ok := stamp(payload)
		if !ok {
			if bytes.Contains(payload, []byte(`"status"`)) {
				return fmt.Errorf("ended: %s", payload)
			}
			continue // A credit.
		}
		if measuring.Load() {
			cl.latency.record(time.Duration(time.Now().UnixNano() - sent))
		}
		if cl.c.scenario == "echo" {
			cl.message(channel(payload))
		}
	}
}

// message queues one request message of a call, stamped now.
func (cl *client) message(call int) {
	b := cl.scratch[:0]
	switch cl.c.wire {
	case "channels":
		b = append(b, `{"channel":`...)
		b = strconv.AppendInt(b, int64(call), 10)
		b = append(b, `,"message":`...)
	case "gateway":
		b = append(b, `{"message":`...)
	}
	b = append(b, `{"t":`...)
	b = strconv.AppendInt(b, time.Now().UnixNano(), 10)
	b = append(b, `,"p":"`...)
	b = append(b, cl.pad...)
	b = append(b, `"}`...)
	if cl.c.wire != "plain" {
		b = append(b, '}')
	}
	cl.scratch = b
	cl.frame(1, b)
}

func (cl *client) frame(op byte, payload []byte) {
	cl.w.WriteByte(0x80 | op)
	if len(payload) < 126 {
		cl.w.WriteByte(0x80 | byte(len(payload)))
	} else {
		cl.w.Write([]byte{0x80 | 126, byte(len(payload) >> 8), byte(len(payload))})
	}
	cl.w.Write([]byte{0, 0, 0, 0})
	cl.w.Write(payload)
}

func (cl *client) read() (byte, []byte, error) {
	var head [2]byte
	if _, err := io.ReadFull(cl.r, head[:]); err != nil {
		return 0, nil, err
	}
	n := int(head[1] & 0x7f)
	if n == 126 {
		var ext [2]byte
		if _, err := io.ReadFull(cl.r, ext[:]); err != nil {
			return 0, nil, err
		}
		n = int(binary.BigEndian.Uint16(ext[:]))
	}
	payload, err := cl.r.Peek(n)
	if err == nil {
		_, err = cl.r.Discard(n)
	}
	return head[0] & 15, payload, err
}

// stamp is the "t" of a message.
func stamp(payload []byte) (int64, bool) {
	_, rest, ok := bytes.Cut(payload, []byte(`"t":`))
	return digits(rest), ok
}

// channel is the number of a channel's frame, 1 on a socket of one call.
func channel(payload []byte) int {
	if rest, ok := bytes.CutPrefix(payload, []byte(`{"channel":`)); ok {
		return int(digits(rest))
	}
	return 1
}

func digits(b []byte) (n int64) {
	for _, d := range b {
		if d < '0' || d > '9' {
			break
		}
		n = n*10 + int64(d-'0')
	}
	return n
}
