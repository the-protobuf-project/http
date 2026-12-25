// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

// Command protoc-gen-transcode is a kiln plugin that generates HTTP/JSON gateways
// from google.api.http annotations. See package httpcmd for what it does and
// takes.
package main

import "github.com/the-protobuf-project/transcode/protoc-gen-transcode/httpcmd"

// version is set by -ldflags "-X main.version=..." at release.
var version = ""

func main() { httpcmd.Main(version) }
