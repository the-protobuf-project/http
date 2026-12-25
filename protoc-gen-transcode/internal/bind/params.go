// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package bind

import (
	"fmt"

	"github.com/the-protobuf-project/kiln/abi/go/irv1"
	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/httprule"
)

// PathVars resolves each variable of route against the request message input
// and checks that it can bind: the field exists, is reachable, can be parsed
// from one path segment, and is not repeated.
func PathVars(lk Lookup, input *irv1.Message, route *httprule.Route) error {
	for _, c := range route.Captures {
		path, err := Resolve(lk, input, c.Field)
		if err != nil {
			return fmt.Errorf("path variable %q: %w", c.Name(), err)
		}
		leaf := path.Leaf()
		if !Bindable(leaf) {
			return fmt.Errorf(
				"path variable %q binds field %q of type %s, which cannot be parsed from a path segment",
				c.Name(), ProtoName(leaf), Kind(leaf),
			)
		}
		// google/api/http.proto says a path variable must not refer to a
		// repeated field, and "**" is no exception: it captures one value, the
		// matched segments joined with "/".
		if Repeated(leaf) {
			return fmt.Errorf(
				"path variable %q binds repeated field %q; a path variable must bind a non-repeated field",
				c.Name(), ProtoName(leaf),
			)
		}
	}
	return nil
}
