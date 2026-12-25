// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package httpcmd

import (
	"fmt"
	"io"
	"os"

	"github.com/the-protobuf-project/kiln/abi/go/plugin"
	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/build"
	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/golang"
	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/rust"
	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/table"
)

// stderr is where the advisory diagnostics go. Tests replace it.
var stderr io.Writer = os.Stderr

// generate is the plugin's entry point, in the order of the old plugin's main:
// the parameters and the domain check, the model, the language, the renderer,
// the files, then each diagnostic on stderr. Every error reaches the user
// through the response.
func generate(g *plugin.Gen) error {
	p, err := parseParams(g.Params())
	if err != nil {
		return err
	}
	m, err := build.Model(g, p.Domain, resolveVersion(), p.Config)
	if err != nil {
		return err
	}
	var files []table.File
	switch p.Lang {
	case "go":
		files, err = golang.Generate(m, p.Dir, p.Package)
		err = wrap("go", err)
	case "rust":
		files, err = rust.Generate(m, p.Dir, p.Package)
		err = wrap("rust", err)
	default:
		return fmt.Errorf("unknown language %q (have: go, rust)", p.Lang)
	}
	if err != nil {
		return err
	}
	for _, f := range files {
		g.Write(f.Name, f.Content)
	}
	for _, d := range m.Diags {
		fmt.Fprintf(stderr, "protoc-gen-transcode: [%s] %s: %s\n", d.Rule, d.Subject, d.Message)
	}
	return nil
}

// wrap names the target in an error of its renderer, as the old plugin did.
func wrap(name string, err error) error {
	if err != nil {
		return fmt.Errorf("target %s: %w", name, err)
	}
	return nil
}
