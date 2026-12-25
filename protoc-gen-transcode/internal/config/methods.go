// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"fmt"

	"go.yaml.in/yaml/v3"
)

// overrides reads a map of code name to HTTP status (http) or close code.
func (c *Config) overrides(key string, n *yaml.Node, http bool) (Overrides, error) {
	list, err := c.entries(key, n)
	if err != nil {
		return nil, err
	}
	out := Overrides{}
	for _, p := range list {
		path := key + "." + p.name
		num, known := code(p.name)
		switch {
		case !known:
			return nil, c.Fail(path, describe(p.val), fmt.Sprintf("unknown code name %q (the error codes are %s)", p.name, errorNames()))
		case num == 0 && http:
			return nil, c.Fail(path, describe(p.val), "OK is not an error code: set the success status with \"success\"; an error code mapped to 200 is a false 2xx")
		case num == 0:
			return nil, c.Fail(path, describe(p.val), "OK is not overridable: 1000 is how every client recognises a normal close")
		}
		lo, hi, what := 400, 599, "an error code takes an HTTP status of 400-599 (no-false-2xx rule)"
		if !http {
			lo, hi, what = 4000, 4999, "RFC 6455 7.4.2 leaves only 4000-4999 to private use"
		}
		if out[num], err = c.number(path, p.val, lo, hi, what); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// methods reads status.methods.
func (c *Config) methods(key string, n *yaml.Node) error {
	list, err := c.entries(key, n)
	if err != nil {
		return err
	}
	for _, p := range list {
		mkey := key + "." + p.name
		fields, err := c.entries(mkey, p.val, "success", "http", "websocket")
		if err != nil {
			return err
		}
		m := &Method{}
		for _, f := range fields {
			fkey := mkey + "." + f.name
			switch f.name {
			case "success":
				m.Success, err = c.number(fkey, f.val, 200, 299, "a 1xx or a 3xx is not a completed call")
			case "http":
				m.HTTP, err = c.overrides(fkey, f.val, true)
			case "websocket":
				m.WebSocket, err = c.overrides(fkey, f.val, false)
				if m.WebSocket == nil {
					m.WebSocket = Overrides{}
				}
			}
			if err != nil {
				return err
			}
		}
		c.Methods[p.name] = m
	}
	return nil
}
