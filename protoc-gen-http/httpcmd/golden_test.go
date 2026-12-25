// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package httpcmd

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/pluginpb"

	"github.com/the-protobuf-project/kiln/abi/go/plugintest"
)

// testdata is the directory of the cases, from this package.
const testdata = "../testdata"

// run serves the plugin in process on an encoded request, as kiln, protoc and
// buf do, and returns the response and what the plugin wrote on stderr.
func run(t *testing.T, req []byte) (*pluginpb.CodeGeneratorResponse, string) {
	t.Helper()
	t.Setenv("KILN_PLUGIN_CACHE", "off")
	// Bazel gives KILN relative to the test's directory, which changes below.
	if k := os.Getenv("KILN"); strings.Contains(k, "/") {
		abs, err := filepath.Abs(k)
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv("KILN", abs)
	}
	// config= is relative to the generator's working directory (README 5.5),
	// which for kiln, protoc and buf is the plugin's directory.
	wd, err := os.Getwd()
	if err != nil || os.Chdir("..") != nil {
		t.Fatalf("cannot enter the plugin's directory: %v", err)
	}
	defer os.Chdir(wd)
	var out, errs bytes.Buffer
	old := stderr
	stderr = &errs
	defer func() { stderr = old }()
	if err := options.Serve(bytes.NewReader(req), &out, generate); err != nil {
		t.Fatal(err)
	}
	resp := &pluginpb.CodeGeneratorResponse{}
	if err := proto.Unmarshal(out.Bytes(), resp); err != nil {
		t.Fatal(err)
	}
	return resp, errs.String()
}

// files returns the files of a response by name.
func files(resp *pluginpb.CodeGeneratorResponse) map[string]string {
	out := map[string]string{}
	for _, f := range resp.GetFile() {
		out[f.GetName()] = f.GetContent()
	}
	return out
}

// TestGolden holds the plugin to golden/ of every case of testdata, below the
// header of each file, run twice: under kiln (the Context comes with the
// request) and detached, as protoc and buf send it (the plugin runs kiln for
// the Context). Both must write the same files, byte for byte.
func TestGolden(t *testing.T) {
	for _, c := range plugintest.Cases(t, testdata) {
		t.Run(c.Name, func(t *testing.T) {
			req := plugintest.Request(t, c.Protos, c.Param, c.Imports)
			under, _ := run(t, req)
			detached, _ := run(t, plugintest.Detach(t, req))
			if under.GetError() != "" || detached.GetError() != "" {
				t.Fatalf("the plugin failed: kiln %q, detached %q", under.GetError(), detached.GetError())
			}
			if !proto.Equal(under, detached) {
				t.Error("kiln and detached write different files")
			}
			for _, d := range goldenDiffs(t, c.Golden, files(under)) {
				t.Error(d)
			}
		})
	}
}

// goldenDiffs lists how got differs from the golden tree dir below the
// headers: none when it does not.
func goldenDiffs(t *testing.T, dir string, got map[string]string) []string {
	t.Helper()
	var diffs []string
	want := goldenFiles(t, dir)
	for name := range want {
		if _, ok := got[name]; !ok {
			diffs = append(diffs, "MISSING "+name+" is in golden/ but not written")
		}
	}
	for name, content := range got {
		w, ok := want[name]
		if !ok {
			diffs = append(diffs, "EXTRA "+name+" is written but not in golden/")
			continue
		}
		if a, b := belowHeader(w), belowHeader(content); a != b {
			diffs = append(diffs, "DIFF "+name+" below the header:\n"+firstDifference(a, b))
		}
	}
	sort.Strings(diffs)
	return diffs
}
