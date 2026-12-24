package main

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// RFC 6455 opcodes (5.2).
const (
	opCont  = 0x0
	opText  = 0x1
	opBin   = 0x2
	opClose = 0x8
	opPing  = 0x9
	opPong  = 0xA
)

// maxPayload bounds what the probe accepts from a server in one frame.
const maxPayload = 64 << 20

type frame struct {
	fin     bool
	op      byte
	payload []byte
}

// encodeFrame builds one masked client frame (RFC 6455 5.2, 5.3).
func encodeFrame(fin bool, op byte, payload []byte, mask [4]byte) []byte {
	b0 := op & 0x0f
	if fin {
		b0 |= 0x80
	}
	out := []byte{b0}
	n := len(payload)
	switch {
	case n < 126:
		out = append(out, 0x80|byte(n))
	case n <= 0xffff:
		out = append(out, 0x80|126, byte(n>>8), byte(n))
	default:
		out = append(out, 0x80|127)
		out = binary.BigEndian.AppendUint64(out, uint64(n))
	}
	out = append(out, mask[:]...)
	start := len(out)
	out = append(out, payload...)
	for i := range payload {
		out[start+i] ^= mask[i%4]
	}
	return out
}

func newMask() [4]byte {
	var m [4]byte
	if _, err := rand.Read(m[:]); err != nil {
		panic(err)
	}
	return m
}

// readFrame reads one server frame. A clean end of stream before the first
// byte is io.EOF; an end inside a frame is io.ErrUnexpectedEOF.
func readFrame(r io.Reader) (frame, error) {
	var h [2]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return frame{}, err
	}
	f := frame{fin: h[0]&0x80 != 0, op: h[0] & 0x0f}
	if h[0]&0x70 != 0 {
		return f, errors.New("reserved bits set in a server frame")
	}
	if h[1]&0x80 != 0 {
		return f, errors.New("server frame is masked")
	}
	n := uint64(h[1] & 0x7f)
	switch n {
	case 126:
		var e [2]byte
		if err := readMore(r, e[:]); err != nil {
			return f, err
		}
		n = uint64(binary.BigEndian.Uint16(e[:]))
	case 127:
		var e [8]byte
		if err := readMore(r, e[:]); err != nil {
			return f, err
		}
		n = binary.BigEndian.Uint64(e[:])
	}
	if f.op >= 8 && (n > 125 || !f.fin) {
		return f, errors.New("invalid control frame from server")
	}
	if n > maxPayload {
		return f, fmt.Errorf("server frame of %d bytes is over the probe limit", n)
	}
	f.payload = make([]byte, n)
	if err := readMore(r, f.payload); err != nil {
		return f, err
	}
	return f, nil
}

// readMore is io.ReadFull where an empty read is already inside a frame.
func readMore(r io.Reader, b []byte) error {
	if len(b) == 0 {
		return nil
	}
	_, err := io.ReadFull(r, b)
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}
