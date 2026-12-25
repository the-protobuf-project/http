// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package httpcmd

import (
	"fmt"
	"sort"
)

// params are the plugin's parameters.
type params struct {
	Lang    string // "rust" (default) or "go"
	Domain  string // API error domain for AIP-193 ErrorInfo; required
	Dir     string // output subdirectory for the generated files
	Strict  string // per-rule severity, e.g. "route:error,aip:warn"
	Config  string // path of http.yaml (README 5.5), relative to the working directory; empty means none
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
		case "config":
			p.Config = v
		case "paths", "module", "annotate_code":
			// protoc-gen-go's parameters: accepted and ignored. This plugin
			// writes no Go package of the protos' own, so it never needs them.
		default:
			if len(k) > 1 && k[0] == 'M' {
				continue // M<file>=<package>, accepted and ignored.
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
