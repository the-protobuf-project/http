// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

// Command protoc-gen-http is the kiln plugin of protoc-gen-http/. This package
// only keeps the old install path working: `go install
// github.com/the-protobuf-project/http/plugin/cmd/protoc-gen-http@latest`
// builds the same plugin as the one at the root of the repository.
package main

import "github.com/the-protobuf-project/http/protoc-gen-http/httpcmd"

// version is set by -ldflags "-X main.version=..." at release.
var version = ""

func main() { httpcmd.Main(version) }
