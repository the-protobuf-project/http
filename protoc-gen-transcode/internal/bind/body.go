// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package bind

import (
	"fmt"
	"strings"

	"github.com/the-protobuf-project/kiln/abi/go/irv1"
	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/model"
)

// Body resolves a rule's body spec against the request message input: nil for
// no body, a wildcard for "*", else the one top-level message field it names.
func Body(lk Lookup, input *irv1.Message, spec string) (*model.Body, error) {
	switch spec {
	case "":
		return nil, nil
	case "*":
		return &model.Body{Wildcard: true}, nil
	}
	if err := topLevel("body", spec); err != nil {
		return nil, err
	}
	path, err := Resolve(lk, input, []string{spec})
	if err != nil {
		return nil, fmt.Errorf("body %q: %w", spec, err)
	}
	leaf := path.Leaf()
	if Repeated(leaf) {
		return nil, fmt.Errorf("body %q names a repeated field, which cannot receive a request body", spec)
	}
	if Kind(leaf) != "message" {
		return nil, fmt.Errorf("body %q names a field of type %s; a body field must be a message", spec, Kind(leaf))
	}
	return &model.Body{FieldJSON: JSONName(leaf)}, nil
}

// ResponseBody checks a rule's response_body spec against the response message
// output. "*" is looked up as a field name, as protokit did.
func ResponseBody(lk Lookup, output *irv1.Message, spec string) error {
	if spec == "" {
		return nil
	}
	if err := topLevel("response_body", spec); err != nil {
		return err
	}
	if _, err := Resolve(lk, output, []string{spec}); err != nil {
		return fmt.Errorf("response_body %q: %w", spec, err)
	}
	return nil
}

// topLevel rejects a dotted body or response_body: google/api/http.proto
// calls both the name of a field, not a field path.
func topLevel(option, value string) error {
	if strings.Contains(value, ".") {
		return fmt.Errorf(
			"%s %q names a nested field; %s must name a top-level field of the message, or %q",
			option, value, option, "*",
		)
	}
	return nil
}
