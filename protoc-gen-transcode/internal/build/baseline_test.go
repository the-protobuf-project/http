// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package build_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/model"
)

// methods are the methods of a built case, by full name.
func methods(m *model.Model) map[string]model.Method {
	out := map[string]model.Method{}
	for _, s := range m.Services {
		for _, me := range s.Methods {
			out[me.FullName] = me
		}
	}
	return out
}

// kilnClass maps the class column of classify.txt to the model's pattern.
var kilnClass = map[string]string{
	"get": "Get", "list": "List", "create": "Create", "update": "Update", "delete": "Delete",
	"batch_get": "BatchGet", "custom": "Custom",
}

// TestClassify: the classes of the model agree with the kiln columns of
// _baseline/classify.txt: the pattern is the class, Mutating is the negation of
// read_only, ServerStream is kiln's server_streaming.
func TestClassify(t *testing.T) {
	for _, line := range readLines(t, filepath.Join(testdata, "_baseline", "classify.txt")) {
		f := strings.Fields(line)
		if len(f) < 8 || strings.HasPrefix(line, "#") {
			continue
		}
		col := map[string]string{}
		for _, kv := range f[2:] {
			if k, v, ok := strings.Cut(kv, "="); ok {
				col[k] = v
			}
		}
		t.Run(f[1], func(t *testing.T) {
			b := run(t, caseDir(f[0]))
			if b.err != nil {
				t.Fatal(b.err)
			}
			m, ok := methods(b.model)[f[1]]
			if !ok {
				t.Fatalf("no method %s", f[1])
			}
			if m.Pattern != kilnClass[col["class"]] {
				t.Errorf("Pattern %q, class %q", m.Pattern, col["class"])
			}
			if m.Mutating != (col["read_only"] == "false") {
				t.Errorf("Mutating %v, read_only %s", m.Mutating, col["read_only"])
			}
			if fmt.Sprint(m.ServerStream) != col["kiln_server_streaming"] {
				t.Errorf("ServerStream %v, kiln %s", m.ServerStream, col["kiln_server_streaming"])
			}
		})
	}
}

// rules spells the bindings of m as bindings.txt spells kiln's: "METHOD PATH
// [body=B]", joined by " ; ".
func rules(m model.Method) string {
	var out []string
	for _, b := range m.Bindings {
		s := b.HTTPMethod + " " + b.Route.Template.Raw
		if b.Body != nil && b.Body.Wildcard {
			s += " body=*"
		} else if b.Body != nil {
			s += " body=" + b.Body.FieldJSON
		}
		out = append(out, s)
	}
	return "[" + strings.Join(out, " ; ") + "]"
}

// caseDir is the directory of the case a baseline file names: NAME_rust, or
// the strict case under _baseline.
func caseDir(name string) string {
	if name == "strict" {
		return filepath.Join(testdata, "_baseline", "strict")
	}
	return filepath.Join(testdata, name+"_rust")
}

// TestBindings: the bindings of the model are those of _baseline/bindings.txt,
// in order, with the old plugin's spelling of the body (the field's JSON name,
// where kiln's own rule keeps the proto name); verb and response_body are not
// fields of a model binding.
func TestBindings(t *testing.T) {
	for _, line := range readLines(t, filepath.Join(testdata, "_baseline", "bindings.txt")) {
		f := strings.Fields(line)
		if len(f) < 2 || strings.HasPrefix(line, "#") {
			continue
		}
		old, _, ok := strings.Cut(strings.TrimPrefix(line, f[0]+" "+f[1]+" old=["), "] kiln=[")
		if !ok || strings.HasPrefix(line, "#") {
			continue
		}
		var want []string
		for _, rule := range strings.Split(old, " ; ") {
			var parts []string
			for _, p := range strings.Fields(rule) {
				if !strings.HasPrefix(p, "response_body=") && !strings.HasPrefix(p, "verb=") {
					parts = append(parts, p)
				}
			}
			if len(parts) > 0 {
				want = append(want, strings.Join(parts, " "))
			}
		}
		t.Run(f[1], func(t *testing.T) {
			b := run(t, caseDir(f[0]))
			if b.err != nil {
				t.Fatal(b.err)
			}
			m, ok := methods(b.model)[f[1]]
			if !ok {
				t.Fatalf("no method %s", f[1])
			}
			if got, w := rules(m), "["+strings.Join(want, " ; ")+"]"; got != w {
				t.Errorf("bindings:\n got %s\nwant %s", got, w)
			}
		})
	}
}
