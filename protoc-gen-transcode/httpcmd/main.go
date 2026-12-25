// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

// Package httpcmd is the program protoc-gen-transcode, as a package: what its main
// package runs. A main package cannot be imported, so it is a shim that calls
// [Main]. It is not an API and may change with any release.
//
// The plugin is a kiln plugin, an ordinary protoc plugin, so kiln, protoc and
// buf all run it:
//
//	kiln --emit=transcode=gen -C transcode.domain=music.example.com
//	protoc --transcode_out=gen --transcode_opt=domain=music.example.com api.proto
//
// It reads the AIP vocabulary once and emits a route table each runtime
// executes (lang=rust or lang=go). Under kiln the API graph and the facts come
// with the request; under protoc and buf the plugin runs kiln to get them, so
// kiln must be installed.
package httpcmd

import (
	"fmt"
	"os"

	"github.com/the-protobuf-project/kiln/abi/go/header"
	"github.com/the-protobuf-project/kiln/abi/go/plugin"
)

// credit is the last line of the header of every generated file.
const credit = "transcode — https://github.com/the-protobuf-project/transcode"

// options are the editions the plugin supports. The zero value is proto2 to
// edition 2024.
var options = plugin.Options{}

// init sets up the header of the generated files. It runs in tests too.
func init() {
	header.SetTool("protoc-gen-transcode")
	header.SetProject(credit)
}

// Main runs the plugin: with "--version" as the only argument it prints
// "protoc-gen-transcode VERSION"; otherwise it serves the request kiln, protoc or
// buf sends. v is the main package's version (empty when none was set).
func Main(v string) {
	version = v
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Printf("protoc-gen-transcode %s\n", resolveVersion())
		return
	}
	options.Run(generate)
}
