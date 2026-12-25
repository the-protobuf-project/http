// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package build_test

import (
	"path/filepath"
	"strings"
	"testing"
)

// notModel are the _errors cases whose message is not the model's business:
// parameters, http.yaml (httpcmd's TestErrors runs it from the plugin's
// directory), the Go target, and a nesting kiln's graph does not show.
func notModel(name string) bool {
	return strings.HasPrefix(name, "param-") || strings.HasPrefix(name, "target-go-") ||
		strings.HasPrefix(name, "config-") || name == "rule-nested-additional"
}

// TestErrors: each _errors case fails with the message the old plugin printed
// after "--http_out: ", byte for byte.
func TestErrors(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join(testdata, "_errors", "*"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no _errors cases: %v", err)
	}
	for _, dir := range dirs {
		name := filepath.Base(dir)
		if notModel(name) {
			continue
		}
		t.Run(name, func(t *testing.T) {
			lines := readLines(t, filepath.Join(dir, "error"))
			want := strings.TrimPrefix(strings.Join(lines[:len(lines)-1], "\n"), "--http_out: ")
			got := run(t, dir)
			if got.err == nil {
				t.Fatalf("built, want the error %q", want)
			}
			if got.err.Error() != want {
				t.Errorf("error:\n got %q\nwant %q", got.err.Error(), want)
			}
		})
	}
}
