// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package graph

import (
	"fmt"

	"github.com/the-protobuf-project/kiln/abi/go/factsv1"
)

// Fact decodes the fact key of the node (kind, name) of the file at path into
// v, and reports whether the node has it. The facts of the file are decoded
// the first time one is asked for.
func (gr *Graph) Fact(path, kind, name, key string, v any) (bool, error) {
	idx, ok := gr.facts[path]
	if !ok {
		d, err := gr.g.FactsFile(path)
		if err != nil {
			return false, err
		}
		idx = map[factsv1.Name]*factsv1.Node{}
		if d != nil {
			idx = d.Index()
		}
		gr.facts[path] = idx
	}
	n := idx[factsv1.Name{Kind: kind, Name: name, File: path}]
	if n == nil {
		return false, nil
	}
	f, ok := n.Facts[key]
	if !ok {
		return false, nil
	}
	if err := f.Decode(v); err != nil {
		return false, fmt.Errorf("%s %s of %s: fact %s: %w", kind, name, path, key, err)
	}
	return true, nil
}
