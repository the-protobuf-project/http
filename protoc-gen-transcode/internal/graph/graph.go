// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

// Package graph reads kiln's API graph and facts for protoc-gen-transcode, one
// file at a time.
//
// kiln sends the graph and the facts of every file of the request, most of
// them imports that the output never reads. Decoding all of it (g.IR(),
// g.Facts()) would cost every run the whole request, so a Graph decodes the
// files to generate when asked, and an imported file the first time a lookup
// follows a type into it, once. The file that declares a name is found in the
// request's descriptors, which are already in memory.
package graph

import (
	"fmt"

	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/the-protobuf-project/kiln/abi/go/factsv1"
	"github.com/the-protobuf-project/kiln/abi/go/irv1"
	"github.com/the-protobuf-project/kiln/abi/go/plugin"
)

// Graph is kiln's graph of one request, decoded as it is read.
type Graph struct {
	g *plugin.Gen
	// files holds the graph of each file decoded so far, nil for a file kiln
	// has no graph of.
	files map[string]*irv1.File
	// messages are those of the decoded files by full name, nested ones
	// included.
	messages map[string]*irv1.Message
	// facts is the facts of each file decoded so far, indexed by node name.
	facts map[string]map[factsv1.Name]*factsv1.Node
}

// New returns the Graph of the request g. It decodes nothing.
func New(g *plugin.Gen) *Graph {
	return &Graph{
		g:        g,
		files:    map[string]*irv1.File{},
		messages: map[string]*irv1.Message{},
		facts:    map[string]map[factsv1.Name]*factsv1.Node{},
	}
}

// File is the graph of the file at path, decoded the first time it is asked
// for. It is nil when kiln has none.
func (gr *Graph) File(path string) (*irv1.File, error) {
	if f, ok := gr.files[path]; ok {
		return f, nil
	}
	f, err := gr.g.IRFile(path)
	if err != nil {
		return nil, err
	}
	gr.files[path] = f
	if f != nil {
		gr.addMessages(f.Messages)
	}
	return f, nil
}

// Generate is the graph of each file to generate, in the request's order.
func (gr *Graph) Generate() ([]*irv1.File, error) {
	var out []*irv1.File
	for _, fd := range gr.g.Generate {
		f, err := gr.File(fd.Path())
		if err != nil {
			return nil, err
		}
		if f == nil {
			return nil, fmt.Errorf("kiln sent no graph of %s", fd.Path())
		}
		out = append(out, f)
	}
	return out, nil
}

// addMessages indexes ms and the messages nested in them.
func (gr *Graph) addMessages(ms []irv1.Message) {
	for i := range ms {
		gr.messages[ms[i].Name] = &ms[i]
		gr.addMessages(ms[i].Messages)
	}
}

// Message is the message with the full name full, such as "pkg.Outer.Inner".
// It reports false when the request has none. A message of an imported file
// decodes that file, once.
func (gr *Graph) Message(full string) (*irv1.Message, bool, error) {
	if m, ok := gr.messages[full]; ok {
		return m, true, nil
	}
	d, err := gr.g.Files.FindDescriptorByName(protoreflect.FullName(full))
	if err != nil {
		return nil, false, nil
	}
	if _, err := gr.File(d.ParentFile().Path()); err != nil {
		return nil, false, err
	}
	m, ok := gr.messages[full]
	return m, ok, nil
}
