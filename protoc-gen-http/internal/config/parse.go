// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"fmt"
	"strconv"

	"go.yaml.in/yaml/v3"
)

// pair is one entry of a mapping.
type pair struct {
	name string
	val  *yaml.Node
}

// describe is a value as an error shows it.
func describe(n *yaml.Node) string {
	switch {
	case n.Kind == yaml.MappingNode:
		return "a mapping"
	case n.Kind == yaml.SequenceNode:
		return "a list"
	case n.Kind == yaml.AliasNode:
		return "an alias"
	case n.Tag == "!!null":
		return "null"
	}
	return n.Value
}

// entries returns the pairs of the mapping n, refusing anything else, a
// repeated key and a key that is not in known. A null counts as an empty
// mapping, so "http:" with nothing after it is allowed.
func (c *Config) entries(key string, n *yaml.Node, known ...string) ([]pair, error) {
	if n.Tag == "!!null" {
		return nil, nil
	}
	if n.Kind != yaml.MappingNode {
		return nil, c.Fail(key, describe(n), "must be a mapping")
	}
	var out []pair
	seen := map[string]bool{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		name, val := n.Content[i].Value, n.Content[i+1]
		path := name
		if key != "" {
			path = key + "." + name
		}
		if n.Content[i].Kind != yaml.ScalarNode {
			return nil, c.Fail(path, describe(val), "a key must be a plain name")
		}
		if seen[name] {
			return nil, c.Fail(path, describe(val), "the key is given twice")
		}
		seen[name] = true
		if known != nil && !contains(known, name) {
			return nil, c.Fail(path, describe(val), "unknown key (have: "+join(known)+")")
		}
		out = append(out, pair{name, val})
	}
	return out, nil
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func join(list []string) string {
	out := ""
	for i, s := range list {
		if i > 0 {
			out += ", "
		}
		out += s
	}
	return out
}

// number reads n as an integer in lo..hi.
func (c *Config) number(key string, n *yaml.Node, lo, hi int, what string) (uint16, error) {
	v, err := strconv.Atoi(n.Value)
	if n.Kind != yaml.ScalarNode || n.Tag != "!!int" || err != nil {
		return 0, c.Fail(key, describe(n), "must be an integer, "+what)
	}
	if v < lo || v > hi {
		return 0, c.Fail(key, describe(n), fmt.Sprintf("outside %d-%d, %s", lo, hi, what))
	}
	return uint16(v), nil
}

// root reads the top level: version, status and websocket.
func (c *Config) root(n *yaml.Node) error {
	list, err := c.entries("", n, "version", "status", "websocket")
	if err != nil {
		return err
	}
	var versioned bool
	for _, p := range list {
		switch p.name {
		case "version":
			if p.val.Tag != "!!int" || p.val.Value != "1" {
				return c.Fail("version", describe(p.val), "only version 1 is read, so a newer file is not read as an older one")
			}
			versioned = true
		case "status":
			if err := c.status(p.val); err != nil {
				return err
			}
		case "websocket":
			if err := c.websocket(p.val); err != nil {
				return err
			}
		}
	}
	if !versioned {
		return c.Fail("version", "(missing)", "required: add \"version: 1\"")
	}
	return nil
}

// status reads the status map.
func (c *Config) status(n *yaml.Node) error {
	list, err := c.entries("status", n, "headers", "http", "websocket", "methods")
	if err != nil {
		return err
	}
	for _, p := range list {
		key := "status." + p.name
		switch p.name {
		case "headers":
			if p.val.Tag != "!!bool" {
				return c.Fail(key, describe(p.val), "must be true or false")
			}
			c.Headers = p.val.Value == "true"
		case "http":
			c.HTTP, err = c.overrides(key, p.val, true)
		case "websocket":
			c.WebSocket, err = c.overrides(key, p.val, false)
		case "methods":
			err = c.methods(key, p.val)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
