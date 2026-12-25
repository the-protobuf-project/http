package transcode

// websocket_session.go is one call over a WebSocket: URL binding done, the
// state machine that ends in exactly one status. It reads and writes frames
// through [frames] and never closes the connection.

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/the-protobuf-project/http/transcode-go/apierr"
	"github.com/the-protobuf-project/http/transcode-go/middleware"
	"github.com/the-protobuf-project/http/transcode-go/ws"
)

// mode is the shape of the method being served.
type mode uint8

const (
	serverStream mode = iota
	clientStream
	bidirectional
)

// errCallEnded is what a handler's Send gets once the call has its status.
var errCallEnded = errors.New("transcode: the call has ended")

// finish is how a call was decided to end. The first one wins.
type finish struct {
	// err is the failure for a status frame, nil for OK.
	err error

	// panicked says err is the gateway's panic error, which no status override
	// moves (it is a 500 over HTTP too).
	panicked bool

	// abort ends the call with no status, with this Close.
	abort  bool
	code   int
	reason string
}

// session is one call: its method, its codec, its inbound frame state, its
// outbound queue and its single ending.
type session struct {
	h      *Handler
	call   *Call
	cx     *middleware.CallCx
	io     frames
	binary bool
	mode   mode

	ctx    context.Context
	cancel context.CancelFunc

	mu       sync.Mutex
	fin      *finish
	endedCh  chan struct{}
	trailers map[string]string
	timer    *time.Timer

	sendMu     sync.Mutex
	sealed     bool
	pending    []byte
	hasPending bool

	// requests holds the messages read and not yet taken; endCh is closed when
	// "end" is read.
	requests chan []byte
	endCh    chan struct{}

	// ended is whether the client's "end" was read, for the pump alone.
	ended bool
}

// newSession builds the session of a call on a connection.
func (h *Handler) newSession(io frames, call *Call, cx *middleware.CallCx, up upgrade) *session {
	s := &session{h: h, call: call, cx: cx, io: io, binary: up.binary, endedCh: make(chan struct{}),
		endCh: make(chan struct{}), requests: make(chan []byte, max(h.socketConfig().RecvBuffer, 1))}
	switch {
	case call.Method.ClientStream && call.Method.ServerStream:
		s.mode = bidirectional
	case call.Method.ClientStream:
		s.mode = clientStream
	}
	// Detached from the request's own cancellation: once the connection is
	// hijacked, net/http still cancels that context on any read error of the
	// socket, an idle timeout included, which would end the call as a failure of
	// the handler instead of a disconnect. The connection reports its own end.
	s.ctx, s.cancel = context.WithCancel(context.WithoutCancel(cx.Ctx))
	// The context the handler and the hooks see is the call's own: it ends with
	// the call, however the call ends.
	cx.Ctx = s.ctx
	return s
}

// hasBody is whether the matched rule declares a body.
func (s *session) hasBody() bool { return s.call.Route != nil && s.call.Route.Body }

// end records how the call ends, and reports whether this was the first.
func (s *session) end(f finish) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fin != nil {
		return false
	}
	s.fin = &f
	close(s.endedCh)
	s.cancel()
	return true
}

// fail ends the call with a failure, sent as a status frame.
func (s *session) fail(err error) { s.end(finish{err: err}) }

// run serves the call until it ends and returns how, for the connection to act
// on.
func (s *session) run(invoke func() error) sessionEnd {
	go s.watch()
	go s.pump()
	s.startDeadline()
	go s.drive(invoke)
	<-s.endedCh
	return s.conclude()
}

// watch ends the call when the connection's reading side does: a client
// disconnect, a protocol error, idleness.
func (s *session) watch() {
	select {
	case <-s.io.Dead():
		s.disconnected(s.io.Err())
	case <-s.endedCh:
	}
}

// disconnected ends the call with no status. The Close it names is the one the
// connection has already queued for the reason, if it has.
func (s *session) disconnected(err error) {
	code, reason := abortFor(err)
	s.h.options.Logger.Debug("websocket call ended without a status", "method", s.call.Method.FullName, "error", err)
	s.end(finish{abort: true, code: code, reason: reason})
}

// abortFor is the Close that answers how the reading side ended.
func abortFor(err error) (int, string) {
	var closeErr *ws.CloseError
	var protocolErr *ws.ProtocolError
	switch {
	case errors.As(err, &closeErr):
		if closeErr.Code != 0 {
			return closeErr.Code, ""
		}
		return ws.CloseNormal, ""
	case errors.As(err, &protocolErr):
		return protocolErr.Code, protocolErr.Reason
	}
	return ws.CloseGoingAway, "idle timeout"
}

// startDeadline arms the deadline of section 7, which covers the whole call
// from the upgrade request. None is armed when the call has none: this
// runtime adds no default of its own.
func (s *session) startDeadline() {
	if s.cx.Deadline <= 0 {
		return
	}
	remaining := max(s.cx.Deadline-time.Since(s.call.started), 0)
	s.mu.Lock()
	s.timer = time.AfterFunc(remaining, func() {
		s.fail(apierr.DeadlineExpired(s.h.domain, s.call.Method.FullName))
	})
	s.mu.Unlock()
}

// drive starts the handler: a server-streaming call after its one message, when
// the rule has a body, and a call that receives a stream at once.
func (s *session) drive(invoke func() error) {
	if s.mode == serverStream && s.hasBody() {
		body, err := s.nextRequest()
		if errors.Is(err, io.EOF) {
			s.fail(apierr.MissingMessage(s.h.domain, s.call.Method.FullName))
		}
		if err != nil {
			return
		}
		s.call.Body = body
	}
	err, panicked := s.protect(invoke)
	s.end(finish{err: err, panicked: panicked})
}

// protect runs the handler and turns a panic into the gateway's INTERNAL, as
// over HTTP.
func (s *session) protect(invoke func() error) (err error, panicked bool) {
	defer func() {
		if recovered := recover(); recovered != nil {
			s.h.options.Logger.Error("handler panicked", "panic", recovered)
			err, panicked = apierr.Panicked(s.h.domain, ""), true
		}
	}()
	return invoke(), false
}
