// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

// Package bind checks one google.api.http rule against the messages it binds:
// the rule's shape, its path variables, its body and its response_body. It
// reproduces the checks of protokit v1.4.3 service.Build, message for message,
// on kiln's graph.
package bind

import (
	"fmt"

	"github.com/the-protobuf-project/kiln/abi/go/irv1"
)

// Rule is one rule of a method, flattened: the primary rule or one entry of
// additional_bindings.
type Rule struct {
	// Method is the HTTP method: "GET", "POST", or the kind of a custom rule.
	Method string

	// Path is the path template as written, custom verb included.
	Path string

	// Body and ResponseBody are the rule's body and response_body specs.
	Body, ResponseBody string
}

// Flatten checks the shape of every rule of a method, in kiln's order, and
// returns them. The primary rule comes first, then each additional binding;
// the first rule with no pattern or no path is an error, so no rule of a
// method is built before every rule is known to be well formed.
func Flatten(rules []irv1.HTTPRule) ([]Rule, error) {
	out := make([]Rule, 0, len(rules))
	for i, r := range rules {
		rule, err := one(r)
		if err != nil {
			if i > 0 {
				return nil, fmt.Errorf("additional_bindings[%d]: %w", i-1, err)
			}
			return nil, err
		}
		out = append(out, rule)
	}
	return out, nil
}

// one checks a rule's pattern: kiln spells a rule with no pattern as an empty
// verb and an empty path.
func one(r irv1.HTTPRule) (Rule, error) {
	if r.Verb == "" && r.Path == "" {
		return Rule{}, fmt.Errorf("the rule declares no pattern (get, post, put, patch, delete, or custom)")
	}
	if r.Path == "" {
		return Rule{}, fmt.Errorf("the %s pattern has an empty path", r.Verb)
	}
	return Rule{Method: r.Verb, Path: r.Path, Body: r.Body, ResponseBody: r.ResponseBody}, nil
}
