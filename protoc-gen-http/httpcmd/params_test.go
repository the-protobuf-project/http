// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package httpcmd

import (
	"strings"
	"testing"
)

func TestParseParams(t *testing.T) {
	cases := []struct {
		name    string
		in      map[string]string
		want    params
		wantErr string
	}{
		{name: "defaults", in: map[string]string{"domain": "a.b"}, want: params{Lang: "rust", Domain: "a.b"}},
		{
			name: "all",
			in:   map[string]string{"lang": "go", "domain": "a.b", "dir": "x", "strict": "route:error", "package": "gw"},
			want: params{Lang: "go", Domain: "a.b", Dir: "x", Strict: "route:error", Package: "gw"},
		},
		{
			name: "accepted and ignored",
			in:   map[string]string{"domain": "a.b", "paths": "source_relative", "module": "m", "annotate_code": "", "Mx.proto": "p"},
			want: params{Lang: "rust", Domain: "a.b"},
		},
		{name: "missing domain", in: map[string]string{"lang": "go"}, wantErr: "required option \"domain\" is missing — add opt: [domain=your.api.host] to your buf.gen.yaml plugin entry. It is stamped into every error response and cannot be derived from the protos"},
		{name: "unknown", in: map[string]string{"domain": "a.b", "bogus": "1"}, wantErr: "no such flag -bogus"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := parseParams(c.in)
			if c.wantErr != "" {
				if err == nil || err.Error() != c.wantErr {
					t.Fatalf("err = %v, want %q", err, c.wantErr)
				}
				return
			}
			if err != nil || got != c.want {
				t.Fatalf("got %+v, %v; want %+v", got, err, c.want)
			}
		})
	}
}

func TestResolveVersion(t *testing.T) {
	old := version
	defer func() { version = old }()
	version = "1.2.3"
	if got := resolveVersion(); got != "1.2.3" {
		t.Errorf("got %q, want 1.2.3 (no \"v\" added)", got)
	}
	version = ""
	if got := resolveVersion(); got == "" || strings.HasPrefix(got, "(") {
		t.Errorf("got %q", got)
	}
}
