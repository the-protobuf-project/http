// Package golang renders the route table the http-go runtime executes.
//
// What it emits is that runtime's whole input: a method table, the flattened
// match sequences, the capture spans, and the route table sorted
// most-specific-first. It is the same table the Rust renderer emits, in Go
// syntax — both are built from the shared view in the table package, so
// neither can decide something about the API the other did not.
package golang

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/model"
	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/table"
)

// Generate renders the model as one Go file per transport: http.go, with the
// methods, the routes and the statuses, and websocket.go, with the close codes.
// Both are always written, so a build that names its outputs can rely on them.
//
// dir is the output directory, relative to the plugin's output root; empty
// means the files sit beside the protos.
// pkg is the Go package name; empty means "routes".
// A model with no services emits nothing.
func Generate(m *model.Model, dir, pkg string) ([]table.File, error) {
	if len(m.Services) == 0 {
		return nil, nil
	}
	if pkg == "" {
		pkg = "routes"
	}
	data, err := newFile(m, pkg)
	if err != nil {
		return nil, err
	}

	var files []table.File
	for _, out := range []struct {
		name     string
		template string
	}{
		{"http.go", "http.go.tmpl"},
		{"websocket.go", "websocket.go.tmpl"},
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
