// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package config

// names are the canonical gRPC code names, indexed by code number (README 5.2).
var names = [17]string{
	"OK", "CANCELLED", "UNKNOWN", "INVALID_ARGUMENT", "DEADLINE_EXCEEDED",
	"NOT_FOUND", "ALREADY_EXISTS", "PERMISSION_DENIED", "RESOURCE_EXHAUSTED",
	"FAILED_PRECONDITION", "ABORTED", "OUT_OF_RANGE", "UNIMPLEMENTED",
	"INTERNAL", "UNAVAILABLE", "DATA_LOSS", "UNAUTHENTICATED",
}

// code returns the number of a code name, 0 for none. "OK" is 0 as well, so
// the second result says whether the name is known.
func code(name string) (int, bool) {
	for i, n := range names {
		if n == name {
			return i, true
		}
	}
	return 0, false
}

// errorNames lists the 16 error codes, for the text of an unknown name.
func errorNames() string {
	out := names[1]
	for _, n := range names[2:] {
		out += ", " + n
	}
	return out
}
