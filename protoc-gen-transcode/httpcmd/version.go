// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package httpcmd

import (
	"regexp"
	"runtime/debug"
	"strings"
)

// version is the main package's version, set by Main.
var version = ""

// pseudoVersion matches the timestamp-and-hash part of a Go pseudo-version.
var pseudoVersion = regexp.MustCompile(`\d{14}-[0-9a-f]{12}`)

// resolveVersion returns the version protoc-gen-transcode prints and stamps into
// every generated file: the release's ldflags value, else the tagged module
// version of a `go install`, else "dev". The value is printed as it is, with
// no "v" added.
//
// A build from a checkout carries a VCS pseudo-version (and "+dirty" with
// local edits), which changes with every commit; stamping it would change
// every header between identical builds, so those are "dev" too.
func resolveVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		v := info.Main.Version
		if v != "" && v != "(devel)" && !pseudoVersion.MatchString(v) && !strings.Contains(v, "+dirty") {
			return v
		}
	}
	return "dev"
}
