package e2e_test

import (
	"testing"

	"github.com/the-protobuf-project/transcode/transcode-go/route"

	shoproutes "example.com/shop/routes"
)

// TestResolve matches paths with the table protoc-gen-transcode wrote for
// shop/v1/shop.proto, executed by the runtime of tpp_transcode.
func TestResolve(t *testing.T) {
	table := shoproutes.NewTable()
	for _, c := range []struct {
		method, path string
		outcome      route.Outcome
		capture      string
		allow        []string
	}{
		{method: "GET", path: "/v1/items/42", outcome: route.Matched, capture: "items/42"},
		{method: "GET", path: "/v1/items", outcome: route.Matched},
		{method: "POST", path: "/v1/items", outcome: route.Matched},
		{method: "DELETE", path: "/v1/items", outcome: route.MethodNotAllowed, allow: []string{"GET", "POST"}},
		{method: "GET", path: "/v1/nothing", outcome: route.NotFound},
	} {
		got := table.Resolve(c.method, c.path)
		if got.Outcome != c.outcome {
			t.Errorf("%s %s: outcome %d, want %d", c.method, c.path, got.Outcome, c.outcome)
			continue
		}
		if c.capture != "" {
			caps, err := got.Captures()
			if err != nil || caps["name"] != c.capture {
				t.Errorf("%s %s: captures %v, %v; want name = %q", c.method, c.path, caps, err, c.capture)
			}
		}
		if c.allow != nil && len(got.Allow) != len(c.allow) {
			t.Errorf("%s %s: Allow %v, want %v", c.method, c.path, got.Allow, c.allow)
		}
	}
}
