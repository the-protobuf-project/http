// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package httpcmd

import "runtime/debug"

// version is the main package's version, set by Main.
var version = ""

// resolveVersion returns the version protoc-gen-http prints: the release's
// ldflags value, else the module version of a `go install`, else "dev". The
// value is printed as it is, with no "v" added.
func resolveVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}
