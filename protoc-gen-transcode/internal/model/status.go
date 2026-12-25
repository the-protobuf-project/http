// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package model

// Codes is the number of gRPC status codes: OK (0) and the 16 error codes.
const Codes = 17

// StatusTable is the effective mapping of one set of methods, indexed by the
// gRPC code number 0..16 (README 5.2 and 6.4.8).
type StatusTable struct {
	// HTTP is the HTTP status of each code. HTTP[0] is the default success
	// status, which Method.Success may override.
	HTTP [Codes]uint16

	// Close is the WebSocket close code of each code. Close[0] is 1000.
	Close [Codes]uint16
}

// DefaultStatuses returns the status tables of a build with no http.yaml: one
// table, the defaults of README 5.2 and 6.4.8.
func DefaultStatuses() []StatusTable {
	t := StatusTable{
		HTTP: [Codes]uint16{
			200, 499, 500, 400, 504, 404, 409, 403, 429,
			400, 409, 400, 501, 500, 503, 500, 401,
		},
	}
	t.Close[0] = 1000
	for i := 1; i < Codes; i++ {
		t.Close[i] = uint16(4000 + i)
	}
	return []StatusTable{t}
}
