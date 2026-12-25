package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

// result collects what the conversation produced.
type result struct {
	mu     sync.Mutex
	frames []map[string]any
	close  map[string]any
	err    string
}

func (r *result) setErr(s string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err == "" {
		r.err = s
	}
}

func errText(err error) string {
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "timeout"
	}
	return err.Error()
}

// fail records why reading stopped. A connection that simply ends is not an
// error: it is a connection without a Close.
func (r *result) fail(err error) {
	switch {
	case err == io.EOF, errors.Is(err, syscall.ECONNRESET), errors.Is(err, net.ErrClosed):
	case errors.Is(err, io.ErrUnexpectedEOF):
		r.setErr("connection ended inside a frame")
	default:
		r.setErr(errText(err))
	}
}

func (r *result) message(op byte, p []byte) {
	m := map[string]any{"type": "text"}
	if op == opBin {
		m["type"] = "binary"
		m["base64"] = base64.StdEncoding.EncodeToString(p)
	} else if v, ok := parseJSON(p); ok {
		m["json"] = v
	} else {
		m["text"] = string(p)
	}
	r.mu.Lock()
	r.frames = append(r.frames, m)
	r.mu.Unlock()
}

// readLoop reads until a Close, the end of the connection or the deadline.
// It answers Pings, reassembles fragments and replies to a Close.
func readLoop(c *wsConn, res *result) {
	var buf []byte
	var msgOp byte
	inMsg := false
	for {
		f, err := readFrame(c.r)
		if err != nil {
			res.fail(err)
			return
		}
		switch f.op {
		case opPing:
			c.write(true, opPong, f.payload)
		case opPong:
		case opClose:
			if len(f.payload) == 1 {
				res.setErr("Close frame with a one byte payload")
				return
			}
			m := map[string]any{"code": 1005, "reason": ""}
			if len(f.payload) >= 2 {
				m["code"] = int(f.payload[0])<<8 | int(f.payload[1])
				m["reason"] = string(f.payload[2:])
				if !utf8.Valid(f.payload[2:]) {
					res.setErr("Close reason is not UTF-8")
				}
			}
			res.mu.Lock()
			res.close = m
			res.mu.Unlock()
			c.replyClose(f.payload)
			return
		case opText, opBin:
			if inMsg {
				res.setErr("data frame inside a fragmented message")
				return
			}
			if f.fin {
				res.message(f.op, f.payload)
			} else {
				inMsg, msgOp, buf = true, f.op, append(buf[:0], f.payload...)
			}
		case opCont:
			if !inMsg {
				res.setErr("continuation frame without a message")
				return
			}
			buf = append(buf, f.payload...)
			if f.fin {
				res.message(msgOp, buf)
				inMsg = false
			}
		default:
			res.setErr("unknown opcode from server")
			return
		}
	}
}

// waitStatuses waits until n frames with a "status" have arrived, which is how
// a conversation on channels knows its calls are over: the connection stays.
func (r *result) waitStatuses(n int, done <-chan struct{}) {
	for {
		seen := 0
		r.mu.Lock()
		for _, f := range r.frames {
			if o, ok := f["json"].(map[string]any); ok && o["status"] != nil {
				seen++
			}
		}
		r.mu.Unlock()
		if seen >= n {
			return
		}
		select {
		case <-done:
			return
		case <-time.After(5 * time.Millisecond):
		}
	}
}

func runStep(c *wsConn, s step) error {
	switch s.kind {
	case "send":
		return c.write(true, opText, s.data)
	case "send-binary":
		return c.write(true, opBin, s.data)
	case "end":
		return c.write(true, opText, []byte(`{"end":{}}`))
	case "send-oversize":
		return c.write(true, opText, bytes.Repeat([]byte("a"), s.n))
	case "send-invalid-utf8":
		return c.write(true, opText, []byte{0xc3, 0x28, 0xff})
	case "send-fragmented":
		h := len(s.data) / 2
		if err := c.write(false, opText, s.data[:h]); err != nil {
			return err
		}
		return c.write(true, opCont, s.data[h:])
	case "close":
		return c.write(true, opClose, []byte{byte(s.n >> 8), byte(s.n)})
	case "sleep":
		time.Sleep(s.d)
	}
	return nil
}

// converse runs the steps while a reader collects the frames, then waits for
// the connection to end (the deadline bounds it).
func converse(c *wsConn, steps []step, res *result) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		readLoop(c, res)
	}()
loop:
	for _, s := range steps {
		select {
		case <-done:
			break loop
		default:
		}
		if s.kind == "wait-statuses" {
			res.waitStatuses(s.n, done)
			continue
		}
		if runStep(c, s) != nil {
			break // the connection is gone; the reader tells how
		}
	}
	<-done
}
