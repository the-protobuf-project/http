// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package bind

import (
	"strings"

	"github.com/the-protobuf-project/kiln/abi/go/irv1"
)

// wellKnown are the messages protojson (or google.api) spells specially; a
// field path never descends into one.
var wellKnown = map[string]bool{
	"google.protobuf.Timestamp": true, "google.protobuf.Duration": true,
	"google.protobuf.FieldMask": true, "google.protobuf.Any": true,
	"google.protobuf.Struct": true, "google.protobuf.Value": true,
	"google.protobuf.ListValue": true, "google.protobuf.NullValue": true,
	"google.protobuf.Empty": true, "google.protobuf.DoubleValue": true,
	"google.protobuf.FloatValue": true, "google.protobuf.Int64Value": true,
	"google.protobuf.UInt64Value": true, "google.protobuf.Int32Value": true,
	"google.protobuf.UInt32Value": true, "google.protobuf.BoolValue": true,
	"google.protobuf.StringValue": true, "google.protobuf.BytesValue": true,
	"google.api.HttpBody": true, "google.longrunning.Operation": true,
}

// stringLike are the messages protojson writes as one bare JSON value, which
// is what makes them bindable from a path segment; the wrappers are too.
var stringLike = map[string]bool{
	"google.protobuf.Timestamp": true, "google.protobuf.Duration": true,
	"google.protobuf.FieldMask": true, "google.protobuf.DoubleValue": true,
	"google.protobuf.FloatValue": true, "google.protobuf.Int64Value": true,
	"google.protobuf.UInt64Value": true, "google.protobuf.Int32Value": true,
	"google.protobuf.UInt32Value": true, "google.protobuf.BoolValue": true,
	"google.protobuf.StringValue": true, "google.protobuf.BytesValue": true,
}

// ProtoName is the proto name of a field: the last part of its full name.
func ProtoName(f irv1.Field) string {
	return f.Name[strings.LastIndex(f.Name, ".")+1:]
}

// JSONName is the protojson name of a field.
func JSONName(f irv1.Field) string {
	if f.JSONName != "" {
		return f.JSONName
	}
	var b strings.Builder
	up := false
	for _, r := range ProtoName(f) {
		switch {
		case r == '_':
			up = true
		case up && r >= 'a' && r <= 'z':
			b.WriteRune(r - 'a' + 'A')
			up = false
		default:
			b.WriteRune(r)
			up = false
		}
	}
	return b.String()
}

// Repeated is whether f is a repeated field; a map is not.
func Repeated(f irv1.Field) bool { return f.Cardinality == "repeated" }

// Kind spells the type of f as the proto source does, "map" for a map and
// "message" for a message or a group.
func Kind(f irv1.Field) string {
	if f.Cardinality == "map" {
		return "map"
	}
	return f.Type
}

// Bindable is whether a value of f can be parsed from one string, which is
// what a path variable supplies. A message qualifies only when protojson
// spells it as a bare value.
func Bindable(f irv1.Field) bool {
	switch Kind(f) {
	case "map":
		return false
	case "message":
		return stringLike[f.TypeName]
	}
	return true
}
