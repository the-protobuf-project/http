package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

// reported are the only response headers the probe prints.
var reported = []string{"sec-websocket-protocol", "sec-websocket-extensions",
	"sec-websocket-version", "connection", "upgrade", "grpc-status", "grpc-status-name",
	"content-type", "www-authenticate", "allow"}

// wsConn is a connection after a successful handshake.
type wsConn struct {
	nc   net.Conn
	r    *bufio.Reader
	wmu  sync.Mutex
	sent bool // a Close frame has been sent
}

// write sends one masked frame.
func (c *wsConn) write(fin bool, op byte, p []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	return c.writeLocked(fin, op, p)
}

func (c *wsConn) writeLocked(fin bool, op byte, p []byte) error {
	if op == opClose {
		c.sent = true
	}
	_, err := c.nc.Write(encodeFrame(fin, op, p, newMask()))
	return err
}

// replyClose answers the server's Close, unless a Close was already sent.
func (c *wsConn) replyClose(p []byte) {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if !c.sent {
		if len(p) > 2 {
			p = p[:2]
		}
		c.writeLocked(true, opClose, p)
	}
}

// handshake is what the server answered to the GET.
type handshake struct {
	status   int
	headers  map[string]string
	body     any
	hasBody  bool
	upgraded bool
	problem  string
}

func (h *handshake) json() map[string]any {
	m := map[string]any{"status": h.status, "headers": h.headers}
	if h.hasBody {
		m["body"] = h.body
	}
	return m
}

// requestHeaders returns the headers to send, the defaults first, then -H
// (a -H replaces the default of the same name).
func requestHeaders(o *options, key string) [][2]string {
	h := [][2]string{{"Host", o.url.Host}}
	if o.plain {
		h = append(h, [2]string{"Connection", "close"})
	} else {
		h = append(h, [2]string{"Upgrade", "websocket"}, [2]string{"Connection", "Upgrade"})
		if !o.noKey {
			h = append(h, [2]string{"Sec-WebSocket-Key", key})
		}
		h = append(h, [2]string{"Sec-WebSocket-Version", o.version})
		if o.subprotocol != "" {
			h = append(h, [2]string{"Sec-WebSocket-Protocol", o.subprotocol})
		}
	}
	if o.origin != "" {
		h = append(h, [2]string{"Origin", o.origin})
	}
	var out [][2]string
	for _, d := range h {
		keep := true
		for _, x := range o.headers {
			keep = keep && !strings.EqualFold(x[0], d[0])
		}
		if keep {
			out = append(out, d)
		}
	}
	return append(out, o.headers...)
}

// connect dials, sends the GET and reads the answer. An error means no
// answer could be had (exit 1); a refusal is a result.
func connect(o *options, deadline time.Time) (*wsConn, *handshake, error) {
	port := o.url.Port()
	if port == "" {
		port = "80"
	}
	d := net.Dialer{Deadline: deadline}
	nc, err := d.Dial("tcp", net.JoinHostPort(o.url.Hostname(), port))
	if err != nil {
		return nil, nil, err
	}
	nc.SetDeadline(deadline)
	kb := make([]byte, 16)
	rand.Read(kb)
	hdrs := requestHeaders(o, base64.StdEncoding.EncodeToString(kb))
	var req strings.Builder
	fmt.Fprintf(&req, "GET %s HTTP/1.1\r\n", o.url.RequestURI())
	sentKey := ""
	for _, x := range hdrs {
		fmt.Fprintf(&req, "%s: %s\r\n", x[0], x[1])
		if strings.EqualFold(x[0], "Sec-WebSocket-Key") {
			sentKey = x[1]
		}
	}
	req.WriteString("\r\n")
	if _, err := io.WriteString(nc, req.String()); err != nil {
		nc.Close()
		return nil, nil, err
	}
	br := bufio.NewReaderSize(nc, 64<<10)
	resp, err := http.ReadResponse(br, &http.Request{Method: "GET"})
	if err != nil {
		nc.Close()
		return nil, nil, fmt.Errorf("no HTTP answer: %w", err)
	}
	hs := &handshake{status: resp.StatusCode, headers: map[string]string{}}
	for _, name := range reported {
		if v := resp.Header.Values(name); len(v) > 0 {
			hs.headers[name] = strings.Join(v, ", ")
		}
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if err != nil {
			hs.problem = "reading the body: " + errText(err)
		}
		hs.hasBody = true
		if v, ok := parseJSON(body); ok {
			hs.body = v
		} else {
			hs.body = string(body)
		}
		nc.Close()
		return nil, hs, nil
	}
	if sentKey != "" {
		sum := sha1.Sum([]byte(sentKey + wsGUID))
		if got := resp.Header.Get("Sec-WebSocket-Accept"); got != base64.StdEncoding.EncodeToString(sum[:]) {
			hs.problem = "bad Sec-WebSocket-Accept: " + got
			nc.Close()
			return nil, hs, nil
		}
	}
	hs.upgraded = true
	return &wsConn{nc: nc, r: br}, hs, nil
}

// parseJSON reports whether b is exactly one JSON value; numbers keep their text.
func parseJSON(b []byte) (any, bool) {
	if !utf8.Valid(b) {
		return nil, false
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v any
	if dec.Decode(&v) != nil {
		return nil, false
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, false
	}
	return v, true
}
