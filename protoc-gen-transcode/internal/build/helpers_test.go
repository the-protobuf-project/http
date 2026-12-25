// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package build_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/the-protobuf-project/kiln/abi/go/plugin"
	"github.com/the-protobuf-project/kiln/abi/go/plugintest"

	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/build"
	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/model"
)

// testdata is the plugin's test data, which holds the baseline of the old
// plugin: _errors/NAME and NAME_rust cases.
const testdata = "../../testdata"

// built is what one case of the test data builds to.
type built struct {
	model *model.Model
	err   error
}

var cache = map[string]built{}

// run builds the model of the case in dir, as the plugin does: kiln compiles
// the protos and sends the request, build.Model reads it. Results are kept,
// since the same case serves several tests.
func run(t testing.TB, dir string) built {
	t.Helper()
	if b, ok := cache[dir]; ok {
		return b
	}
	param, err := os.ReadFile(filepath.Join(dir, "params"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var imports string
	if info, err := os.Stat(filepath.Join(dir, "imports")); err == nil && info.IsDir() {
		imports = filepath.Join(dir, "imports")
	}
	req := plugintest.Request(t, filepath.Join(dir, "proto"), strings.TrimSpace(string(param)), imports)
	// config= is relative to the generator's working directory, which is the
	// plugin's directory; the tests run two levels below it.
	var cfg string
	for _, kv := range strings.Split(string(param), ",") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(kv), "config="); ok {
			cfg = filepath.Join("..", "..", v)
		}
	}
	var b built
	plugintest.Generate(t, plugin.Options{}, req, func(g *plugin.Gen) error {
		b.model, b.err = build.Model(g, "d", "test", cfg)
		return nil
	})
	cache[dir] = b
	return b
}

// readLines returns the lines of a baseline file.
func readLines(t testing.TB, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimRight(string(data), "\n"), "\n")
}
