// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package httpcmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/the-protobuf-project/kiln/abi/go/plugintest"
)

// wantStderr is what the plugin writes for a case: the diagnostic lines the
// old plugin wrote (_baseline/stderr/NAME.txt: "protoc-gen-http: [RULE] ..."
// lines, then "protoc exit=N"), without the "[aip]" ones, which kiln now
// reports itself. Anything else in the file (buf's warning of the optional
// cases) came from the tool, not the plugin. The lines start with the plugin's
// name, which was protoc-gen-http when they were stored.
func wantStderr(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(testdata, "_baseline", "stderr", name+".txt"))
	if os.IsNotExist(err) && newCase(name) {
		return "" // the new plugin's own cases write nothing on stderr
	}
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for _, l := range strings.SplitAfter(string(data), "\n") {
		if rest, ours := strings.CutPrefix(l, "protoc-gen-http: ["); ours && !strings.HasPrefix(rest, "aip]") {
			out.WriteString("protoc-gen-transcode: [" + rest)
		}
	}
	return out.String()
}

// newCase is whether the case is the new plugin's own and has no stderr file of
// the old one: the editions, http.yaml (status_, channels_) and streaming input (stream_).
func newCase(name string) bool {
	for _, p := range []string{"edition", "status_", "stream_", "channels_"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// TestStderr: each case writes the diagnostics of its _baseline/stderr file on
// stderr, in the same order, under kiln and detached.
func TestStderr(t *testing.T) {
	for _, c := range plugintest.Cases(t, testdata) {
		t.Run(c.Name, func(t *testing.T) {
			req := plugintest.Request(t, c.Protos, c.Param, c.Imports)
			want := wantStderr(t, c.Name)
			for kind, r := range map[string][]byte{"kiln": req, "detached": plugintest.Detach(t, req)} {
				if _, got := run(t, r); got != want {
					t.Errorf("%s: stderr %q, want %q", kind, got, want)
				}
			}
		})
	}
}
