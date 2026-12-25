package transcode

// websocket.go is the upgrade pipeline: everything of README 6.4.3 that comes
// before the 101, in its order. The first failure is the one reported.

import (
	"net/http"

	"github.com/the-protobuf-project/http/transcode-go/apierr"
	"github.com/the-protobuf-project/http/transcode-go/middleware"
	"github.com/the-protobuf-project/http/transcode-go/route"
)

// serveUpgrade serves a request that asks for a WebSocket.
//
// The three parts are kept apart: the checks here, which end in an HTTP
// response; [session], the state of one call; and the connection, which runs
// one session and turns its final status into the Close (websocket_conn.go).
func (h *Handler) serveUpgrade(w http.ResponseWriter, r *http.Request, path string) {
	// 1. Routing: by path, over streaming methods, the HTTP method ignored.
	resolved := h.table.ResolveStreaming(path)
	if resolved.Outcome != route.Matched {
		resolved = h.table.Resolve(http.MethodGet, path)
		if h.routeFailed(w, r, &resolved, path) {
			return
		}
	}
	method, ok := h.table.Method(resolved.Route.Handler)
	if !ok {
		h.renderError(w, apierr.BindingMismatch(resolved.Route.Template, h.domain, ""))
		return
	}
	handler := resolved.Route.Handler
	if !method.ServerStream && !method.ClientStream {
		h.reportFailure(w, apierr.WebSocketNotSupported(h.domain, method.FullName), handler)
		return
	}

	// 2 to 4. The handshake, the Origin, the subprotocol.
	key, err := h.checkHandshake(r, method.FullName)
	if err == nil {
		err = h.checkOrigin(r, method.FullName)
	}
	var up upgrade
	if err == nil {
		up, err = h.chooseProtocol(r, method.FullName)
	}
	if err != nil {
		h.reportFailure(w, err, handler)
		return
	}
	up.key = key

	// 5. URL binding.
	call, err := h.newSocketCall(r, &resolved, method, up)
	if err == nil {
		if binder, ok := h.dispatch.(UpgradeBinder); ok {
			err = binder.BindUpgrade(call)
		}
	}
	if err != nil {
		h.reportFailure(w, err, handler)
		return
	}

	h.serveSocketCall(w, call, up)
}

// serveSocketCall runs steps 6 and 7 and opens the connection.
//
// The completion phase runs once, with the call's final outcome, whatever
// happened: a refusal before the 101 or the status of a call that was open.
func (h *Handler) serveSocketCall(w http.ResponseWriter, call *Call, up upgrade) {
	selected := h.interceptors(call.Handler)
	cx := newCallCx(call.cx, call.started)
	outcome := middleware.Outcome{Status: http.StatusSwitchingProtocols}
	defer func() { h.runComplete(cx, selected, outcome) }()
	refuse := func(err error) {
		failure := h.reportFailure(w, err, call.Handler)
		outcome = middleware.Outcome{Status: failure.HTTP, Err: failure}
	}

	// 6. Middleware, once, before the 101. The deadline is read after the route
	// phase, so one a hook set or capped is the one the call gets.
	if err := h.runRoute(call.cx, selected); err != nil {
		refuse(err)
		return
	}
	cx.Deadline, _ = middleware.ParseGrpcTimeout(cx.Metadata.Text("grpc-timeout"))
	if err := runRequest(cx, selected); err != nil {
		refuse(err)
		return
	}

	// 7. The dispatcher.
	invoke, err := h.socketInvoker(call)
	if err != nil {
		refuse(err)
		return
	}

	end, opened, err := h.runConnection(w, call, cx, up, invoke)
	switch {
	case err != nil:
		refuse(err)
	case opened && end.failure != nil:
		outcome = middleware.Outcome{Status: end.failure.HTTP, Err: end.failure}
	}
}

// socketInvoker is the dispatcher call for the method, or UNIMPLEMENTED when
// the dispatcher cannot serve it.
func (h *Handler) socketInvoker(call *Call) (func(*session) error, error) {
	if call.Method.ClientStream {
		if dispatcher, ok := h.dispatch.(DuplexDispatcher); ok {
			return func(s *session) error { return dispatcher.DispatchDuplex(call, &Duplex{s: s}) }, nil
		}
		return nil, call.Errorf(apierr.Unimplemented,
			"This method streams its requests, which this transcoder was not built to serve.")
	}
	if dispatcher, ok := h.dispatch.(StreamDispatcher); ok {
		return func(s *session) error { return dispatcher.DispatchStream(call, &Stream{sess: s}) }, nil
	}
	return nil, call.Errorf(apierr.Unimplemented,
		"This method streams its response, which this transcoder was not built to serve.")
}
