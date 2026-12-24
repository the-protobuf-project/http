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
// cases) came from the tool, not the plugin.
func wantStderr(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(testdata, "_baseline", "stderr", name+".txt"))
	if os.IsNotExist(err) && strings.HasPrefix(name, "edition") {
		return "" // the edition cases are the new plugin's; their mirrors write nothing either
	}
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for _, l := range strings.SplitAfter(string(data), "\n") {
		if strings.HasPrefix(l, "protoc-gen-http: [") && !strings.HasPrefix(l, "protoc-gen-http: [aip]") {
			out.WriteString(l)
		}
	}
	return out.String()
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
