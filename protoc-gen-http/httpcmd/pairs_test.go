// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package httpcmd

import (
	"regexp"
	"strings"
	"testing"

	"github.com/the-protobuf-project/kiln/abi/go/plugintest"
)

// Go and Rust describe the same API. A per-language golden cannot show that:
// each would be consistent while describing a different route table. These
// tests run the two cases of a pair (NAME_go and NAME_rust, the same protos)
// and compare what each emitted, and generate every case twice.

// templates matches the quoted path templates of a generated route table.
var templates = regexp.MustCompile(`"(/[^"]*)"`)

// methodsGo and methodsRust match the method constants in handler-index order.
var (
	methodsGo   = regexp.MustCompile(`(?m)^\tMethod(\w+) = (\d+)$`)
	methodsRust = regexp.MustCompile(`(?m)^\s{4}(\w+) = (\d+),`)
)

// mutatingRust and mutatingGo match the mutating answer of each method.
var (
	mutatingRust = regexp.MustCompile(`Method::(\w+) => (true|false),`)
	mutatingGo   = regexp.MustCompile(`(?s)FullName:\s+"[^"]*\.(\w+)",.*?Mutating:\s+(true|false),`)
)

// pairs returns the names of the cases that have a _go and a _rust form.
func pairs(t *testing.T) map[string][2]plugintest.Case {
	t.Helper()
	all := map[string]plugintest.Case{}
	for _, c := range plugintest.Cases(t, testdata) {
		all[c.Name] = c
	}
	out := map[string][2]plugintest.Case{}
	for name, g := range all {
		if base, ok := strings.CutSuffix(name, "_go"); ok {
			if r, ok := all[base+"_rust"]; ok {
				out[base] = [2]plugintest.Case{g, r}
			}
		}
	}
	if len(out) < 10 {
		t.Fatalf("only %d pairs of cases", len(out))
	}
	return out
}

// generated runs the plugin on a case and returns its files.
func generated(t *testing.T, c plugintest.Case) map[string]string {
	t.Helper()
	resp, _ := run(t, plugintest.Request(t, c.Protos, c.Param, c.Imports))
	if resp.GetError() != "" {
		t.Fatalf("%s: %s", c.Name, resp.GetError())
	}
	return files(resp)
}

// firsts lists the first group of each match of re in src.
func firsts(re *regexp.Regexp, src string) []string {
	var out []string
	for _, m := range re.FindAllStringSubmatch(src, -1) {
		out = append(out, m[1])
	}
	return out
}

// TestTargetsAgree: for each pair, Go and Rust emit the same routes in the
// same order (scan order is resolution), number the methods alike, and say the
// same of each method's mutability.
func TestTargetsAgree(t *testing.T) {
	for name, p := range pairs(t) {
		t.Run(name, func(t *testing.T) {
			g, r := generated(t, p[0]), generated(t, p[1])
			dir := strings.TrimSuffix(firstKey(g, "tables.go"), "tables.go")
			rdir := strings.TrimSuffix(firstKey(r, "mod.rs"), "mod.rs")
			sameList(t, "routes", firsts(templates, g[dir+"routes.go"]), firsts(templates, r[rdir+"routes.rs"]))
			sameList(t, "methods", firsts(methodsGo, g[dir+"tables.go"]), firsts(methodsRust, r[rdir+"mod.rs"]))
			n := len(firsts(methodsGo, g[dir+"tables.go"]))
			sameList(t, "mutability", mutability(mutatingGo, g[dir+"tables.go"], n), mutability(mutatingRust, r[rdir+"mod.rs"], n))
		})
	}
}

// firstKey returns the key of files that ends with suffix, or suffix.
func firstKey(files map[string]string, suffix string) string {
	for k := range files {
		if strings.HasSuffix(k, suffix) {
			return k
		}
	}
	return suffix
}

// mutability lists "Method=answer" for the first n matches of re, which in
// mod.rs are the method-by-method answers of mutating() (the later ones are
// other questions asked of each method, in the same shape).
func mutability(re *regexp.Regexp, src string, n int) []string {
	var out []string
	for _, m := range re.FindAllStringSubmatch(src, -1) {
		out = append(out, m[1]+"="+m[2])
	}
	return out[:min(n, len(out))]
}

// sameList fails t when two lists differ, naming the first position.
func sameList(t *testing.T, what string, a, b []string) {
	t.Helper()
	if len(a) != len(b) {
		t.Fatalf("%s: go has %d, rust %d\ngo:   %v\nrust: %v", what, len(a), len(b), a, b)
	}
	for i := range a {
		if a[i] != b[i] {
			t.Errorf("%s %d: go %q, rust %q", what, i, a[i], b[i])
		}
	}
}

// TestDeterministic: every case, under both languages, is generated twice with
// the same bytes, and the files carry the error domain of the case.
func TestDeterministic(t *testing.T) {
	for _, c := range plugintest.Cases(t, testdata) {
		t.Run(c.Name, func(t *testing.T) {
			first, second := generated(t, c), generated(t, c)
			if len(first) != len(second) {
				t.Fatalf("file counts differ: %d then %d", len(first), len(second))
			}
			var stamped bool
			for name, content := range first {
				if second[name] != content {
					t.Errorf("%s differs between runs", name)
				}
				stamped = stamped || strings.Contains(content, "music.example.com")
			}
			if !stamped {
				t.Error("no file carries the error domain")
			}
		})
	}
}
