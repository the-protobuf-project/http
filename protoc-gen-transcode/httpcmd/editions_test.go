// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package httpcmd

import (
	"testing"

	"github.com/the-protobuf-project/kiln/abi/go/plugintest"
)

// TestEditionsEqualTheirMirror: each edition case writes the files its mirror
// writes, header included (testdata/_baseline/EDITIONS: the protos are the
// mirror's, spelled in edition 2023 or 2024 so every field resolves as it
// did, and the params are the same).
func TestEditionsEqualTheirMirror(t *testing.T) {
	cases := map[string]plugintest.Case{}
	for _, c := range plugintest.Cases(t, testdata) {
		cases[c.Name] = c
	}
	for _, ed := range []string{"2023", "2024"} {
		for _, kind := range []string{"proto2", "proto3"} {
			for _, lang := range []string{"go", "rust"} {
				mirror := map[string]string{"proto2": "proto2", "proto3": "query"}[kind] + "_" + lang
				name := "edition" + ed + "_" + kind + "_" + lang
				t.Run(name, func(t *testing.T) {
					c, m := cases[name], cases[mirror]
					if c.Name == "" || m.Name == "" {
						t.Fatalf("cases %q and %q must exist", name, mirror)
					}
					if c.Param != m.Param {
						t.Errorf("params %q, the mirror's %q", c.Param, m.Param)
					}
					got, _ := run(t, plugintest.Request(t, c.Protos, c.Param, c.Imports))
					want, _ := run(t, plugintest.Request(t, m.Protos, m.Param, m.Imports))
					if got.GetError() != "" || want.GetError() != "" {
						t.Fatalf("the plugin failed: %q, mirror %q", got.GetError(), want.GetError())
					}
					g, w := files(got), files(want)
					if len(g) == 0 || len(g) != len(w) {
						t.Fatalf("files: %d, the mirror's %d", len(g), len(w))
					}
					for n, content := range w {
						if g[n] != content {
							t.Errorf("%s differs from the mirror's:\n%s", n, firstDifference(content, g[n]))
						}
					}
				})
			}
		}
	}
}
