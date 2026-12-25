// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"fmt"

	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/graph"
)

// patterns spell each value of the fact aip.method_class as the runtimes do.
var patterns = map[string]string{
	"get": "Get", "list": "List", "create": "Create", "update": "Update",
	"delete": "Delete", "undelete": "Undelete",
	"batch_get": "BatchGet", "batch_create": "BatchCreate",
	"batch_update": "BatchUpdate", "batch_delete": "BatchDelete",
	"custom": "Custom",
}

// classify reads what kiln knows of the method full in the file at path: its
// AIP pattern (the fact aip.method_class) and whether it changes state (the
// negation of aip.read_only). A missing fact is an error, not a guess.
func classify(gr *graph.Graph, path, full string) (pattern string, mutating bool, err error) {
	var class string
	if ok, err := gr.Fact(path, "method", full, "aip.method_class", &class); err != nil {
		return "", false, err
	} else if !ok {
		return "", false, fmt.Errorf("kiln sent no fact aip.method_class for it")
	}
	pattern, ok := patterns[class]
	if !ok {
		return "", false, fmt.Errorf("the fact aip.method_class of it is %q, which this plugin does not know", class)
	}
	var readOnly bool
	if ok, err := gr.Fact(path, "method", full, "aip.read_only", &readOnly); err != nil {
		return "", false, err
	} else if !ok {
		return "", false, fmt.Errorf("kiln sent no fact aip.read_only for it")
	}
	return pattern, !readOnly, nil
}
