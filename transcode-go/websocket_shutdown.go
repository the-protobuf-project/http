package transcode

// websocket_shutdown.go is how open WebSocket calls end when the server does.
// net/http does not cover them: a hijacked connection is no longer its own.

import (
	"context"
	"sync"

	"github.com/the-protobuf-project/http/transcode-go/apierr"
)

// socketSet is the open sessions. The zero value is ready.
type socketSet struct {
	mu      sync.Mutex
	open    map[*session]func()
	closing bool
	empty   chan struct{}
}

// closed reports whether the handler is shutting down.
func (s *socketSet) closed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closing
}

// add registers a session and how to drop its connection. It is false once
// shutdown has begun.
func (s *socketSet) add(sess *session, drop func()) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.open == nil {
		s.open = map[*session]func(){}
	}
	s.open[sess] = drop
	return !s.closing
}

// remove forgets a session, and wakes a shutdown waiting for the last one.
func (s *socketSet) remove(sess *session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.open, sess)
	if s.closing && len(s.open) == 0 && s.empty != nil {
		close(s.empty)
		s.empty = nil
	}
}

// Shutdown ends every open WebSocket call with UNAVAILABLE (reason
// SHUTTING_DOWN), refuses new upgrades, and waits for the calls to finish
// their closing handshakes. It returns ctx's error, after dropping what is
// left, if they do not finish in time.
//
// [net/http.Server.Shutdown] does not cover hijacked connections, so a
// deployment calls this beside it.
func (h *Handler) Shutdown(ctx context.Context) error {
	set := &h.sockets
	set.mu.Lock()
	set.closing = true
	sessions := make([]*session, 0, len(set.open))
	for s := range set.open {
		sessions = append(sessions, s)
	}
	var wait chan struct{}
	if len(set.open) > 0 {
		wait = make(chan struct{})
		set.empty = wait
	}
	set.mu.Unlock()

	for _, s := range sessions {
		s.fail(apierr.ShuttingDown(h.domain, s.call.Method.FullName))
	}
	if wait == nil {
		return nil
	}
	select {
	case <-wait:
		return nil
	case <-ctx.Done():
		set.mu.Lock()
		for _, drop := range set.open {
			drop()
		}
		set.mu.Unlock()
		return ctx.Err()
	}
}
