// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package build_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestGoldenCases: every NAME_rust case builds, and the diagnostics are the
// "[route]" lines the old plugin wrote to stderr for it.
func TestGoldenCases(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join(testdata, "*_rust"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no cases: %v", err)
	}
	for _, dir := range dirs {
		name := filepath.Base(dir)
		t.Run(name, func(t *testing.T) {
			got := run(t, dir)
			if got.err != nil {
				t.Fatalf("does not build: %v", got.err)
			}
			var have []string
			for _, d := range got.model.Diags {
				have = append(have, fmt.Sprintf("protoc-gen-transcode: [%s] %s: %s", d.Rule, d.Subject, d.Message))
			}
			stderr := filepath.Join(testdata, "_baseline", "stderr", name+".txt")
			if _, err := os.Stat(stderr); err != nil {
				t.Skipf("no baseline stderr: %v", err)
			}
			var want []string
			for _, line := range readLines(t, stderr) {
				// Stored under the plugin's name before the project was renamed.
				if rest, ok := strings.CutPrefix(line, "protoc-gen-http: [route] "); ok {
					want = append(want, "protoc-gen-transcode: [route] "+rest)
				}
			}
			if !slices.Equal(have, want) {
				t.Errorf("diagnostics:\n got %q\nwant %q", have, want)
			}
		})
	}
}
