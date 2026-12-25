package transcode

// websocket_frames.go reads a call's inbound frames (README 6.4.5).

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"

	"github.com/the-protobuf-project/http/transcode-go/apierr"
	"github.com/the-protobuf-project/http/transcode-go/ws"
)

// frameKind is what an inbound frame means.
type frameKind uint8

const (
	frameMessage frameKind = iota + 1
	frameEnd
)

// errNotFrame is a text frame that is not a JSON object.
var errNotFrame = errors.New("not a JSON object")

// readFrame reads the next inbound frame of the call.
//
// A frame that breaks a rule ends the call itself, and the error returned is
// the one it ended with, so a caller only has to stop. A message is the body
// the HTTP request would have had: the value of "message" under the JSON codec,
// the whole binary frame under the proto codec.
func (s *session) readFrame() (frameKind, []byte, error) {
	m, err := s.io.Recv(s.ctx)
	if err != nil {
		if s.ctx.Err() == nil {
			s.disconnected(err)
		}
		return 0, nil, err
	}
	method := s.call.Method.FullName

	if m.Op == ws.OpBinary {
		switch {
		case !s.binary:
			return 0, nil, s.abort(ws.CloseUnsupported, "binary message under the JSON codec")
		case s.ended:
			return 0, nil, s.reject(apierr.MessageAfterEnd(s.h.domain, method))
		}
		return frameMessage, m.Data, nil
	}

	if s.ended && !s.binary {
		return 0, nil, s.reject(apierr.MessageAfterEnd(s.h.domain, method))
	}
	keys, values, err := parseObject(m.Data)
	if s.binary && contains(keys, "message") {
		return 0, nil, s.abort(ws.CloseUnsupported, "text message with a message key under the proto codec")
	}
	switch {
	case s.ended:
		return 0, nil, s.reject(apierr.MessageAfterEnd(s.h.domain, method))
	case err != nil || len(keys) != 1:
		return 0, nil, s.reject(apierr.MalformedFrame(s.h.domain, method))
	case keys[0] == "message" && !s.binary:
		return frameMessage, values[0], nil
	case keys[0] == "end":
		s.ended = true
		return frameEnd, nil, nil
	}
	return 0, nil, s.reject(apierr.MalformedFrame(s.h.domain, method))
}

// reject ends the call with a failure in a status frame, and returns it.
func (s *session) reject(err error) error {
	s.fail(err)
	return err
}

// abort ends the call with a protocol close and no status, and returns why.
func (s *session) abort(code int, reason string) error {
	s.end(finish{abort: true, code: code, reason: reason})
	return &ws.ProtocolError{Code: code, Reason: reason}
}

// pump reads the client's frames for as long as the call runs, so a frame that
// breaks a rule ends the call whether or not the handler is reading. Messages
// wait in a bounded buffer for [session.nextRequest]; when it is full the pump
// stops reading, and so the gateway stops reading and the client is slowed
// through TCP (README 6.4.10).
//
// A server-streaming call takes no message when its rule has no body and one
// when it has, and a further message ends the call.
func (s *session) pump() {
	allowed := -1 // A stream of requests takes any number.
	if s.mode == serverStream {
		allowed = 0
		if s.hasBody() {
			allowed = 1
		}
	}
	received := 0
	for {
		kind, body, err := s.readFrame()
		if err != nil {
			return
		}
		if kind == frameEnd {
			close(s.endCh)
			continue // Whatever follows is a frame after end.
		}
		if allowed >= 0 && received >= allowed {
			s.fail(apierr.UnexpectedMessage(s.hasBody(), s.h.domain, s.call.Method.FullName))
			return
		}
		received++
		select {
		case s.requests <- body:
		case <-s.endedCh:
			return
		}
	}
}

// nextRequest returns the next request message, io.EOF once the client has sent
// "end" and every message before it has been returned, and the failure the call
// ended with if it ended first.
func (s *session) nextRequest() ([]byte, error) {
	select {
	case body := <-s.requests:
		return body, nil
	case <-s.endCh:
		// The pump queued every message before it read "end".
		select {
		case body := <-s.requests:
			return body, nil
		default:
			return nil, io.EOF
		}
	case <-s.endedCh:
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.fin.err != nil {
			return nil, s.fin.err
		}
		return nil, errCallEnded
	}
}

// parseObject reads a JSON object and returns its keys with their raw values,
// in order. It does not collapse a repeated key, so two of them count as two.
func parseObject(data []byte) (keys []string, values []json.RawMessage, err error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	if open, e := dec.Token(); e != nil || open != json.Delim('{') {
		return nil, nil, errNotFrame
	}
	for dec.More() {
		token, e := dec.Token()
		key, ok := token.(string)
		if e != nil || !ok {
			return keys, values, errNotFrame
		}
		var raw json.RawMessage
		if e := dec.Decode(&raw); e != nil {
			return keys, values, errNotFrame
		}
		keys, values = append(keys, key), append(values, raw)
	}
	if _, e := dec.Token(); e != nil {
		return keys, values, errNotFrame
	}
	if _, e := dec.Token(); !errors.Is(e, io.EOF) {
		return keys, values, errNotFrame
	}
	return keys, values, nil
}

// contains reports whether a list holds a string.
func contains(list []string, want string) bool {
	for _, have := range list {
		if have == want {
			return true
		}
	}
	return false
}
