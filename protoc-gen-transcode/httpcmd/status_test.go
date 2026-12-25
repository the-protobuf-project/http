// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package httpcmd

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/the-protobuf-project/kiln/abi/go/plugintest"
)

// What a table says of each method and of the whole API, in both languages
// (README 5.5: the Go and Rust tables carry the same effective mapping).
var (
	goTables   = regexp.MustCompile(`(?m)^\t\{(\d[^}]*)\},$`)
	rustTables = regexp.MustCompile(`(?m)^    \[(\d[^\]]*)\],$`)

	goPerMethod   = regexp.MustCompile(`ClientStream:\s+(\w+),\n\s+Success:\s+(\d+),\n\s+Status:\s+(\d+),`)
	rustPerMethod = regexp.MustCompile(`client_stream: (\w+),\n\s+success: (\d+),\n\s+status: (\d+),`)

	goHeaders   = regexp.MustCompile(`const StatusHeaders = (\w+)`)
	rustHeaders = regexp.MustCompile(`STATUS_HEADERS: bool = (\w+);`)
)

// all lists every match of re in src as the groups joined by "/", spaces
// removed and lower-cased (Go and Rust name the fields alike up to case).
func all(re *regexp.Regexp, src string) []string {
	var out []string
	for _, m := range re.FindAllStringSubmatch(src, -1) {
		out = append(out, strings.ToLower(strings.ReplaceAll(strings.Join(m[1:], "/"), " ", "")))
	}
	return out
}

// TestStatusesAgree: for each pair, Go and Rust carry the same status tables
// in the same order, the same client_stream, success and table of each method,
// and the same status headers.
func TestStatusesAgree(t *testing.T) {
	for name, p := range pairs(t) {
		t.Run(name, func(t *testing.T) {
			g, r := generated(t, p[0]), generated(t, p[1])
			gs, rs := g[firstKey(g, "http.go")], r[firstKey(r, "http.rs")]
			statuses := all(goTables, gs)
			closes := all(goTables, g[firstKey(g, "websocket.go")])
			if len(statuses) == 0 || len(statuses) != len(closes) {
				t.Fatalf("go has %d status and %d close-code tables, want as many of each", len(statuses), len(closes))
			}
			sameList(t, "statuses", statuses, all(rustTables, rs))
			sameList(t, "close codes", closes, all(rustTables, r[firstKey(r, "websocket.rs")]))
			sameList(t, "per method", all(goPerMethod, gs), all(rustPerMethod, rs))
			sameList(t, "headers", all(goHeaders, gs), all(rustHeaders, rs))
		})
	}
}

// guardRails is the list of README 5.2 and 5.5, each with the case that holds
// the generator to it, and what its message must name.
var guardRails = []struct{ rule, dir, key, value string }{
	{"an unknown code name", "config-unknown-code", "status.http.ALREADY_EXIST", "409"},
	{"OK in an error map", "config-ok-in-http", "status.http.OK", "200"},
	{"OK in a close map", "config-ok-in-websocket", "status.websocket.OK", "4000"},
	{"an error code outside 400-599", "config-http-range", "status.methods.t.status.v1.Shop.GetOrder.http.NOT_FOUND", "302"},
	{"a success outside 200-299", "config-success-range", "status.methods.t.status.v1.Shop.CreateOrder.success", "302"},
	{"204 for a response that is not Empty", "config-success-204", "status.methods.t.status.v1.Shop.CreateOrder.success", "204"},
	{"a success on a streaming method", "config-success-streaming", "status.methods.t.status.v1.Shop.WatchOrders.success", "200"},
	{"a method that does not exist", "config-unknown-method", "status.methods.t.status.v1.Shop.CreateOrders", "a mapping"},
	{"an unknown key, top", "config-unknown-key-top", "statuses", "a mapping"},
	{"an unknown key, status", "config-unknown-key-status", "status.hedaers", "false"},
	{"an unknown key, method", "config-unknown-key-method", "status.methods.t.status.v1.Shop.GetOrder.succes", "200"},
	{"a close code outside 4000-4999", "config-close-range", "status.websocket.UNAVAILABLE", "5000"},
	{"a websocket map on a unary method", "config-websocket-unary", "status.methods.t.status.v1.Shop.GetOrder.websocket", "a mapping"},
	{"a binding under the channel path", "config-channels-shadowed", "websocket.channels", "/v1/chat"},
	{"a channel path that is not literal", "config-channels-not-literal", "websocket.channels", "/v1/{name=channels}"},
	{"a version other than 1", "config-version", "version", "2"},
	{"no version", "config-no-version", "version", "(missing)"},
}

// TestGuardRails: each refusal of README 5.2 and 5.5 fails the build, and the
// error names the file, the key and the value.
func TestGuardRails(t *testing.T) {
	for _, g := range guardRails {
		t.Run(g.dir, func(t *testing.T) {
			dir := filepath.Join(testdata, "_errors", g.dir)
			param, err := os.ReadFile(filepath.Join(dir, "params"))
			if err != nil {
				t.Fatal(err)
			}
			resp, _ := run(t, plugintest.Request(t, filepath.Join(dir, "proto"), strings.TrimSpace(string(param))))
			want := "testdata/_errors/" + g.dir + "/http.yaml: key " + g.key + ": value " + g.value + ": "
			if !strings.HasPrefix(resp.GetError(), want) {
				t.Errorf("%s: error %q, want it to start with %q", g.rule, resp.GetError(), want)
			}
		})
	}
}

// TestStreamingRefusals: a rule with no body on a client-streaming or
// bidirectional method (README 6.4.6) and two streaming bindings that overlap
// by path with the HTTP method ignored (README 6.4.2).
func TestStreamingRefusals(t *testing.T) {
	for dir, want := range map[string]string{
		"stream-no-body-client": "t.v1.S.M: binding 0 (GET /v1/a): a client-streaming or bidirectional rule must declare a body",
		"stream-no-body-bidi":   "t.v1.S.M: binding 0 (POST /v1/{name=things/*}:talk): a client-streaming or bidirectional rule must declare a body",
		"stream-overlap":        `ambiguous streaming routes: GET "/v1/events" (t.v1.S.Watch binding 0) and POST "/v1/events" (t.v1.S.Push binding 0) both match "/v1/events" by path`,
	} {
		t.Run(dir, func(t *testing.T) {
			d := filepath.Join(testdata, "_errors", dir)
			resp, _ := run(t, plugintest.Request(t, filepath.Join(d, "proto"), "domain=example.com,lang=go"))
			if !strings.HasPrefix(resp.GetError(), want) {
				t.Errorf("error %q, want it to start with %q", resp.GetError(), want)
			}
		})
	}
}
