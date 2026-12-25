// Package rust renders the route table grpc-http runtime executes.
//
// What it emits is that runtime's whole input: a method enum, the flattened
// match sequences, the capture spans, and the route table sorted
// most-specific-first. It is the same table the Go renderer emits, in Rust
// syntax — both are built from the shared view in the table package, so
// neither can decide something about the API the other did not.
package rust

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/model"
	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/table"
)

// Generate renders the model as one Rust file per transport, behind the module
// facade mod.rs: http.rs, with the methods, the routes and the statuses, and
// websocket.rs, with the close codes. All are always written, so a build that
// names its outputs can rely on them.
//
// dir is the output directory, relative to the plugin's output root; empty
// means the files sit beside the protos.
// pkg is ignored: Rust names a module by its directory.
// A model with no services emits nothing.
func Generate(m *model.Model, dir, pkg string) ([]table.File, error) {
	if len(m.Services) == 0 {
		return nil, nil
	}
	data, err := newFile(m)
	if err != nil {
		return nil, err
	}

	var files []table.File
	for _, out := range []struct {
		name     string
		template string
	}{
		{"mod.rs", "mod.rs.tmpl"},
		{"http.rs", "http.rs.tmpl"},
		{"websocket.rs", "websocket.rs.tmpl"},
	} {
		var buf bytes.Buffer
		if err := render(&buf, out.template, data); err != nil {
			return nil, fmt.Errorf("%s: %w", out.name, err)
		}
		files = append(files, table.File{Name: path(dir, out.name), Content: buf.Bytes()})
	}
	return files, nil
}

// path joins the output directory with a file name.
func path(dir, name string) string {
	if dir == "" {
		return name
	}
	return strings.TrimSuffix(dir, "/") + "/" + name
}
