// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"fmt"

	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/httprule"
	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/model"
)

// streamConflicts refuses two streaming bindings that overlap by path with the
// HTTP method ignored (README 6.4.2). An upgrade request is a GET whatever the
// binding says, so it is matched by path against the streaming methods only,
// and the HTTP method is the one thing that would tell two such bindings
// apart. Two bindings of one HTTP method are already refused by the ordinary
// check; a pair one of them wins by specificity is not ambiguous by path.
func streamConflicts(m *model.Model) error {
	var routes []*httprule.Route
	orig := map[*httprule.Route]*httprule.Route{}
	for _, svc := range m.Services {
		for _, me := range svc.Methods {
			if !me.ServerStream && !me.ClientStream {
				continue
			}
			for _, b := range me.Bindings {
				// A copy with no HTTP method: Overlaps compares it.
				r := *b.Route
				r.HTTPMethod = ""
				routes = append(routes, &r)
				orig[&r] = b.Route
			}
		}
	}
	for _, c := range httprule.Conflicts(routes) {
		return fmt.Errorf(
			"ambiguous streaming routes: %s %q (%s) and %s %q (%s) both match %q by path, and an upgrade request does not say which HTTP method it means (README 6.4.2)",
			orig[c.A].HTTPMethod, c.A.Template.Raw, c.A.Source,
			orig[c.B].HTTPMethod, c.B.Template.Raw, c.B.Source, c.Example,
		)
	}
	return nil
}
