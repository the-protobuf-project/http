// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package httpcmd

import (
	"fmt"
	"sort"

	"github.com/the-protobuf-project/kiln/abi/go/plugin"
)

// params are the plugin's parameters.
type params struct {
	Lang    string // "rust" (default) or "go"
	Domain  string // API error domain for AIP-193 ErrorInfo; required
	Dir     string // output subdirectory for the generated files
	Strict  string // per-rule severity, e.g. "route:error,aip:warn"
	Package string // Go package name for lang=go; empty means "routes" (the old help text said "gateway"; the code wrote "routes")
}

// parseParams reads the parameters of a request. Keys are checked in sorted
// order so the error does not depend on map order.
func parseParams(kv map[string]string) (params, error) {
	p := params{Lang: "rust"}
	keys := make([]string, 0, len(kv))
	for k := range kv {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := kv[k]
		switch k {
		case "lang":
			p.Lang = v
		case "domain":
			p.Domain = v
		case "dir":
			p.Dir = v
		case "strict":
			p.Strict = v
		case "package":
			p.Package = v
		case "paths", "module", "annotate_code":
			// OPEN (gate): the user has not decided how paths=, module=,
			// M...= and a missing go_package are reported, nor how an unknown
			// parameter is. For now these are accepted and ignored, and any
			// other key fails as the old plugin's flag set did.
		default:
			if len(k) > 1 && k[0] == 'M' {
				continue // M<file>=<package>, ignored (OPEN (gate)).
			}
			return params{}, fmt.Errorf("no such flag -%s", k)
		}
	}
	if p.Domain == "" {
		return params{}, fmt.Errorf(
			"required option \"domain\" is missing — add opt: [domain=your.api.host] " +
				"to your buf.gen.yaml plugin entry. It is stamped into every error " +
				"response and cannot be derived from the protos",
		)
	}
	return p, nil
}

// generate is the plugin's entry point. The model and the renderers are not
// built yet, so after the parameters it says so.
func generate(g *plugin.Gen) error {
	if _, err := parseParams(g.Params()); err != nil {
		return err
	}
	return fmt.Errorf("protoc-gen-http: the model and the renderers are not built yet; this is the skeleton of the kiln plugin")
}
