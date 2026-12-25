package main

import (
	"bufio"
	"bytes"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"testing"
)

// conn is the server side of one test connection.
type conn struct {
	nc  net.Conn
	br  *bufio.Reader
	req *http.Request
}

// startServer runs h for every connection, in its own goroutine, and returns
// the ws:// URL.
func startServer(t *testing.T, h func(*conn)) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			nc, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer nc.Close()
				br := bufio.NewReader(nc)
				req, err := http.ReadRequest(br)
				if err != nil {
					return
				}
				h(&conn{nc: nc, br: br, req: req})
			}()
		}
	}()
	return "ws://" + ln.Addr().String() + "/v1/path?x=1"
}

// accept sends the 101, choosing subprotocol when it is not empty.
func (c *conn) accept(subprotocol string) {
	sum := sha1.Sum([]byte(c.req.Header.Get("Sec-WebSocket-Key") + wsGUID))
	s := "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + base64.StdEncoding.EncodeToString(sum[:]) + "\r\n"
	if subprotocol != "" {
		s += "Sec-WebSocket-Protocol: " + subprotocol + "\r\n"
	}
	io.WriteString(c.nc, s+"\r\n")
}

// send writes one unmasked server frame.
func (c *conn) send(fin bool, op byte, p []byte) {
	b0 := op
	if fin {
		b0 |= 0x80
	}
	out := []byte{b0}
	if len(p) < 126 {
		out = append(out, byte(len(p)))
	} else {
		out = append(out, 126, byte(len(p)>>8), byte(len(p)))
	}
	c.nc.Write(append(out, p...))
}

func (c *conn) sendClose(code int, reason string) {
	c.send(true, opClose, append([]byte{byte(code >> 8), byte(code)}, reason...))
}

// recv reads one client frame and checks that it is masked.
func (c *conn) recv(t *testing.T) frame {
	t.Helper()
	var h [2]byte
	if _, err := io.ReadFull(c.br, h[:]); err != nil {
		t.Errorf("server read: %v", err)
		return frame{}
	}
	if h[1]&0x80 == 0 {
		t.Errorf("client frame is not masked")
	}
	n := int(h[1] & 0x7f)
	if n == 126 {
		var e [2]byte
		io.ReadFull(c.br, e[:])
		n = int(binary.BigEndian.Uint16(e[:]))
	} else if n == 127 {
		var e [8]byte
		io.ReadFull(c.br, e[:])
		n = int(binary.BigEndian.Uint64(e[:]))
	}
	var m [4]byte
	io.ReadFull(c.br, m[:])
	p := make([]byte, n)
	io.ReadFull(c.br, p)
	for i := range p {
		p[i] ^= m[i%4]
	}
	return frame{fin: h[0]&0x80 != 0, op: h[0] & 0x0f, payload: p}
}

// probe runs wsprobe against url and returns the exit code and stdout.
func probe(t *testing.T, url string, args ...string) (int, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(append(args, url), &out, &errb)
	if code != 0 && errb.Len() > 0 {
		t.Logf("stderr: %s", errb.String())
	}
	return code, out.String()
}

func mustEqual(t *testing.T, name, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n got: %s\nwant: %s", name, got, want)
	}
}
