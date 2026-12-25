package transcode

// status.go resolves the status of a call from its method's status table
// (README 5.2). The runtime reads the numbers a generated table carries and
// never http.yaml.

import (
	"github.com/the-protobuf-project/http/transcode-go/apierr"
	"github.com/the-protobuf-project/http/transcode-go/route"
)

// defaultStatus is the mapping of README 5.2 and 6.4.8, used by a table with no
// status tables of its own and to fill an entry a table leaves at zero.
var defaultStatus = func() route.StatusTable {
	var table route.StatusTable
	for i := range table.HTTP {
		table.HTTP[i] = uint16(apierr.Code(i).HTTPStatus())
		table.Close[i] = uint16(4000 + i)
	}
	table.Close[0] = 1000
	return table
}()

// CallStatus is everything a transport needs to report how a call ended.
type CallStatus struct {
	// Code is the gRPC code, OK for a call that succeeded.
	Code apierr.Code

	// HTTP is the HTTP status the call has or would have had: the success
	// status for OK, the resolved status of the failure otherwise.
	HTTP int

	// Close is the WebSocket close code (README 6.4.8): Close[code] of the
	// method's table, 1000 for OK.
	Close int

	// Error is the README 5.1 error object with HTTP resolved, so its envelope
	// "code" is HTTP. Nil for OK.
	Error *apierr.Error
}

// Status gives, for a method and the error that ended its call (nil for none),
// the gRPC code, the HTTP status, the close code and the error object.
//
// A status the handler named explicitly on a successful reply is not known
// here; the success status is the method's override or the table default.
func (h *Handler) Status(method route.Method, err error) CallStatus {
	table := h.statusTable(method)
	if err == nil {
		return CallStatus{
			Code:  apierr.OK,
			HTTP:  h.successStatus(method, 0),
			Close: int(pick(table.Close[0], defaultStatus.Close[0])),
		}
	}
	failure := h.failure(err, &method)
	index := codeIndex(failure.Code)
	return CallStatus{
		Code:  failure.Code,
		HTTP:  failure.HTTP,
		Close: int(pick(table.Close[index], defaultStatus.Close[index])),
		Error: failure,
	}
}

// failure normalizes an error and resolves its HTTP status. A nil method means
// the failure arose before a method was chosen (a routing failure), so no
// override applies (README 5.2).
func (h *Handler) failure(err error, method *route.Method) *apierr.Error {
	normalized := h.asAPIError(err)
	resolved := *normalized
	resolved.HTTP = h.resolveHTTP(normalized, method)
	return &resolved
}

// resolveHTTP picks the status of a failure: the one named in code, then the
// method's table, then the default.
func (h *Handler) resolveHTTP(failure *apierr.Error, method *route.Method) int {
	index := codeIndex(failure.Code)
	if status, named := failure.NamedHTTP(); named {
		if status >= 400 && status <= 599 {
			return status
		}
		// A false 2xx (or a status no client can read) set in code on a failed
		// call: ignored, and the next status in the order is used.
		h.options.Logger.Warn("ignoring a status set on a failed call",
			"status", status, "code", failure.Code.String())
	}
	if method != nil {
		status := h.statusTable(*method).HTTP[index]
		if status >= 400 && status <= 599 {
			return int(status)
		}
	}
	return int(defaultStatus.HTTP[index])
}

// statusTable returns the status table of a method.
func (h *Handler) statusTable(method route.Method) route.StatusTable {
	tables := h.table.Statuses()
	if len(tables) == 0 {
		return defaultStatus
	}
	index := int(method.Status)
	if index >= len(tables) {
		index = 0
	}
	return tables[index]
}

// successStatus is the success status of a call: the one the handler named
// (0 for none), else the method's override, else the table's default.
func (h *Handler) successStatus(method route.Method, explicit int) int {
	switch {
	case explicit != 0:
		return explicit
	case method.Success != 0:
		return int(method.Success)
	}
	return int(pick(h.statusTable(method).HTTP[0], defaultStatus.HTTP[0]))
}

// codeIndex is the table index of an error code; a code outside 1..16 is
// UNKNOWN, so an error never indexes the success entry.
func codeIndex(code apierr.Code) int {
	if code < 1 || code > 16 {
		return int(apierr.Unknown)
	}
	return int(code)
}

// pick returns value, or fallback when value is zero.
func pick(value, fallback uint16) uint16 {
	if value == 0 {
		return fallback
	}
	return value
}
