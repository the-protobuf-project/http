// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func load(t *testing.T, text string) (*Config, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "http.yaml")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return Load(path)
}

// TestLoad reads the whole of README 5.5.
func TestLoad(t *testing.T) {
	c, err := load(t, `version: 1
status:
  headers: false
  http: { FAILED_PRECONDITION: 412 }
  websocket: { UNAVAILABLE: 4503 }
  methods:
    a.B.C:
      success: 201
      http: { ALREADY_EXISTS: 422 }
      websocket: { ALREADY_EXISTS: 4409 }
`)
	if err != nil {
		t.Fatal(err)
	}
	m := c.Methods["a.B.C"]
	switch {
	case c.Headers, c.HTTP[9] != 412, c.WebSocket[14] != 4503:
		t.Errorf("globals: %+v", c)
	case m == nil, m.Success != 201, m.HTTP[6] != 422, m.WebSocket[6] != 4409:
		t.Errorf("method: %+v", m)
	}
	if c, err := load(t, "version: 1\nwebsocket: { channels: /v1/channels }\n"); err != nil || c.Channels != "/v1/channels" {
		t.Errorf("channels: %+v, %v", c, err)
	}
	if c, err := load(t, "version: 1\n"); err != nil || !c.Headers || len(c.Methods) != 0 {
		t.Errorf("version only: %+v, %v", c, err)
	}
}

// TestRefusals: each refusal names the key and the value.
func TestRefusals(t *testing.T) {
	for _, tc := range []struct{ name, text, key, value string }{
		{"empty", "", "version", "(missing)"},
		{"no version", "status: {}\n", "version", "(missing)"},
		{"version 2", "version: 2\n", "version", "2"},
		{"version text", "version: one\n", "version", "one"},
		{"unknown top", "version: 1\nx: 1\n", "x", "1"},
		{"unknown websocket key", "version: 1\nwebsocket: {channel: /v1/c}\n", "websocket.channel", "/v1/c"},
		{"channel path without a slash", "version: 1\nwebsocket: {channels: v1/c}\n", "websocket.channels", "v1/c"},
		{"channel path with a trailing slash", "version: 1\nwebsocket: {channels: /v1/c/}\n", "websocket.channels", "/v1/c/"},
		{"channel path with a verb", "version: 1\nwebsocket: {channels: \"/v1/c:open\"}\n", "websocket.channels", "/v1/c:open"},
		{"channel path that is the root", "version: 1\nwebsocket: {channels: /}\n", "websocket.channels", "/"},
		{"channel path that is a number", "version: 1\nwebsocket: {channels: 5}\n", "websocket.channels", "5"},
		{"unknown status", "version: 1\nstatus: {hedaers: true}\n", "status.hedaers", "true"},
		{"unknown method key", "version: 1\nstatus: {methods: {a.B.C: {succes: 200}}}\n", "status.methods.a.B.C.succes", "200"},
		{"unknown code", "version: 1\nstatus: {http: {ALREADY_EXIST: 409}}\n", "status.http.ALREADY_EXIST", "409"},
		{"OK http", "version: 1\nstatus: {http: {OK: 200}}\n", "status.http.OK", "200"},
		{"OK websocket", "version: 1\nstatus: {websocket: {OK: 4000}}\n", "status.websocket.OK", "4000"},
		{"http 399", "version: 1\nstatus: {http: {NOT_FOUND: 399}}\n", "status.http.NOT_FOUND", "399"},
		{"http 600", "version: 1\nstatus: {http: {NOT_FOUND: 600}}\n", "status.http.NOT_FOUND", "600"},
		{"http text", "version: 1\nstatus: {http: {NOT_FOUND: gone}}\n", "status.http.NOT_FOUND", "gone"},
		{"success 199", "version: 1\nstatus: {methods: {a.B.C: {success: 199}}}\n", "status.methods.a.B.C.success", "199"},
		{"success 300", "version: 1\nstatus: {methods: {a.B.C: {success: 300}}}\n", "status.methods.a.B.C.success", "300"},
		{"close 3999", "version: 1\nstatus: {websocket: {NOT_FOUND: 3999}}\n", "status.websocket.NOT_FOUND", "3999"},
		{"close 5000", "version: 1\nstatus: {methods: {a.B.C: {websocket: {NOT_FOUND: 5000}}}}\n", "status.methods.a.B.C.websocket.NOT_FOUND", "5000"},
		{"headers text", "version: 1\nstatus: {headers: maybe}\n", "status.headers", "maybe"},
		{"duplicate", "version: 1\nstatus: {http: {NOT_FOUND: 404, NOT_FOUND: 410}}\n", "status.http.NOT_FOUND", "410"},
		{"list", "version: 1\nstatus: [1]\n", "status", "a list"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := load(t, tc.text)
			if err == nil {
				t.Fatal("loaded")
			}
			e, ok := err.(*Error)
			if !ok || e.Key != tc.key || e.Value != tc.value || !strings.Contains(e.Error(), "http.yaml: key "+tc.key+": value "+tc.value+": ") {
				t.Errorf("got %v, want key %q value %q", err, tc.key, tc.value)
			}
		})
	}
}

// TestSecondDocument and TestMissingFile: the rest of the input.
func TestSecondDocument(t *testing.T) {
	if _, err := load(t, "version: 1\n---\nversion: 1\n"); err == nil {
		t.Error("two documents loaded")
	}
	if _, err := Load(filepath.Join(t.TempDir(), "none.yaml")); err == nil {
		t.Error("a missing file loaded")
	}
}
