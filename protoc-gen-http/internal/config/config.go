// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

// Package config reads http.yaml (README 5.5), the one optional file the
// generator takes besides the protos. It checks everything that needs no proto:
// the version, the keys, the code names and the ranges. The checks that need
// the compiled protos (the method names, 204, streaming) are the builder's.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"

	"go.yaml.in/yaml/v3"
)

// Overrides maps a gRPC error code number (1..16) to a number: an HTTP status
// in status.http, a close code in status.websocket.
type Overrides map[int]uint16

// Method is the settings of one status.methods entry.
type Method struct {
	// Success is the success status, 0 when the key is absent.
	Success uint16

	// HTTP and WebSocket are the overrides of the method; nil when the key is
	// absent.
	HTTP, WebSocket Overrides
}

// Config is a parsed and checked http.yaml.
type Config struct {
	// File is the path the file was read from, as the parameter gave it.
	File string

	// Channels is websocket.channels, the path of the channel endpoint (README
	// 6.5); empty when absent.
	Channels string

	// Headers is status.headers, true when absent.
	Headers bool

	// HTTP and WebSocket are the overrides of every method.
	HTTP, WebSocket Overrides

	// Methods are the status.methods entries by full method name.
	Methods map[string]*Method
}

// MethodNames returns the names of status.methods in sorted order, so a check
// over them reports the same first problem on every run.
func (c *Config) MethodNames() []string {
	out := make([]string, 0, len(c.Methods))
	for n := range c.Methods {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Error is a refused setting: the file, the key, the value and the reason.
type Error struct {
	File, Key, Value, Reason string
}

func (e *Error) Error() string {
	return fmt.Sprintf("%s: key %s: value %s: %s", e.File, e.Key, e.Value, e.Reason)
}

// Fail makes the error of a setting of this file, for the checks of the
// builder.
func (c *Config) Fail(key, value, reason string) error {
	return &Error{File: c.File, Key: key, Value: value, Reason: reason}
}

// Load reads the file at path, which is relative to the working directory, and
// refuses anything the README does not define.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("config %s: %w", path, err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, &Error{path, "version", "(missing)", "the file is empty; \"version: 1\" is required"}
		}
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, &Error{path, "(document)", "(second document)", "one document only"}
	}
	c := &Config{File: path, Headers: true, Methods: map[string]*Method{}}
	if err := c.root(doc.Content[0]); err != nil {
		return nil, err
	}
	return c, nil
}
