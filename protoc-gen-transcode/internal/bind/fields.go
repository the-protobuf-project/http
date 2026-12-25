// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package bind

import (
	"fmt"
	"strings"

	"github.com/the-protobuf-project/kiln/abi/go/irv1"
)

// Lookup finds a message of the request by full name.
type Lookup interface {
	Message(full string) (*irv1.Message, bool, error)
}

// Path is a resolved field path into a message: the field at each step.
type Path struct {
	Fields []irv1.Field
}

// Leaf is the last field of the path.
func (p Path) Leaf() irv1.Field { return p.Fields[len(p.Fields)-1] }

// Resolve walks a dotted proto field path from msg. Every step but the last
// must be a singular message: "book.author.name" needs "book" and "author" to
// be messages, and a repeated one has no single value to descend into.
func Resolve(lk Lookup, msg *irv1.Message, parts []string) (Path, error) {
	if msg == nil {
		return Path{}, fmt.Errorf("no message to resolve against")
	}
	var path Path
	current := msg
	for i, name := range parts {
		if current == nil {
			return Path{}, fmt.Errorf("%q is not a message, so %q cannot be reached through it",
				strings.Join(parts[:i], "."), strings.Join(parts, "."))
		}
		f, ok := field(current, name)
		if !ok {
			return Path{}, fmt.Errorf("message %s has no field %q", current.Name, name)
		}
		path.Fields = append(path.Fields, f)
		if i == len(parts)-1 {
			break
		}
		if Repeated(f) {
			return Path{}, fmt.Errorf("field %q is repeated, so %q cannot be reached through it",
				name, strings.Join(parts, "."))
		}
		next, err := descend(lk, f)
		if err != nil {
			return Path{}, err
		}
		current = next
	}
	return path, nil
}

// field is the field of msg with the proto name name.
func field(msg *irv1.Message, name string) (irv1.Field, bool) {
	for _, f := range msg.Fields {
		if ProtoName(f) == name {
			return f, true
		}
	}
	return irv1.Field{}, false
}

// descend is the message a path continues into through f: nil for a scalar, an
// enum, a map and a well-known type, which protojson spells as a leaf.
func descend(lk Lookup, f irv1.Field) (*irv1.Message, error) {
	if f.Cardinality == "map" || f.Type != "message" || wellKnown[f.TypeName] {
		return nil, nil
	}
	m, _, err := lk.Message(f.TypeName)
	return m, err
}
