// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestVersionFlag: a binary built with -ldflags "-X main.version=..." prints
// "protoc-gen-transcode VERSION" for --version, with the value as given.
func TestVersionFlag(t *testing.T) {
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("no go tool on PATH: cannot build the binary")
	}
	bin := filepath.Join(t.TempDir(), "protoc-gen-transcode")
	build := exec.Command(goTool, "build", "-ldflags", "-X main.version=9.8.7", "-o", bin, ".")
	build.Env = os.Environ()
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	out, err := exec.Command(bin, "--version").Output()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.TrimSpace(string(out)), "protoc-gen-transcode 9.8.7"; got != want {
		t.Errorf("--version = %q, want %q", got, want)
	}
}
