// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"fmt"

	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/config"
	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/model"
)

// empty is the response message that a 204 may be given to (README 5.2).
const empty = "google.protobuf.Empty"

// applyConfig writes the effective mapping of http.yaml into the model
// (README 5.5): table 0 from the global maps, one table for each distinct
// mapping a method needs, the success status of each method, and the status
// headers. It first checks what needs the compiled protos: each method named
// exists, a 204 answers google.protobuf.Empty, a success status is on a unary
// method and a websocket map is on a method WebSocket serves.
func applyConfig(m *model.Model, c *config.Config) error {
	methods := map[string]*model.Method{}
	for i := range m.Services {
		for j := range m.Services[i].Methods {
			me := &m.Services[i].Methods[j]
			methods[me.FullName] = me
		}
	}
	for _, name := range c.MethodNames() {
		if err := checkMethod(c, methods[name], name); err != nil {
			return err
		}
	}

	base := model.DefaultStatuses()[0]
	set(&base, c.HTTP, c.WebSocket)
	tables := []model.StatusTable{base}
	for i := range m.Services {
		for j := range m.Services[i].Methods {
			me := &m.Services[i].Methods[j]
			mc, ok := c.Methods[me.FullName]
			if !ok {
				continue
			}
			me.Success = mc.Success
			t := base
			set(&t, mc.HTTP, mc.WebSocket)
			if me.Status, ok = index(&tables, t); !ok {
				return c.Fail("status.methods."+me.FullName, "a mapping", fmt.Sprintf("more than %d distinct status mappings; a method's table index is 8 bits", maxTables))
			}
		}
	}
	m.Statuses = tables
	m.StatusHeaders = c.Headers
	return nil
}

// checkMethod is the guard rails of one status.methods entry that need the
// protos. me is nil when the compiled protos have no method of that name.
func checkMethod(c *config.Config, me *model.Method, name string) error {
	key := "status.methods." + name
	mc := c.Methods[name]
	switch {
	case me == nil:
		return c.Fail(key, "a mapping", "no such method among the files to generate; a renamed rpc would lose its overrides without notice")
	case mc.Success == 204 && me.Response != empty:
		return c.Fail(key+".success", "204", fmt.Sprintf("a 204 has no body, so the response message %s would be dropped; only %s may be given a 204", me.Response, empty))
	case mc.Success != 0 && (me.ServerStream || me.ClientStream):
		return c.Fail(key+".success", fmt.Sprint(mc.Success), "a streaming method has no success status: its status line is written with the first message, before the outcome is known (README 6.2)")
	case mc.WebSocket != nil && !me.ServerStream && !me.ClientStream:
		return c.Fail(key+".websocket", "a mapping", "a unary method is never served over WebSocket, so this could never take effect")
	}
	return nil
}

// set applies the overrides of a code to a table.
func set(t *model.StatusTable, http, websocket config.Overrides) {
	for code, v := range http {
		t.HTTP[code] = v
	}
	for code, v := range websocket {
		t.Close[code] = v
	}
}

// maxTables is how many status tables a method's 8-bit index can tell apart.
const maxTables = 256

// index returns the position of t in tables, appending it first when no table
// is equal to it, so methods with one mapping share one table. It reports false
// when t would be table maxTables: the index would wrap and the method would
// silently take the mapping of another.
func index(tables *[]model.StatusTable, t model.StatusTable) (uint8, bool) {
	for i, o := range *tables {
		if o == t {
			return uint8(i), true
		}
	}
	if len(*tables) == maxTables {
		return 0, false
	}
	*tables = append(*tables, t)
	return uint8(len(*tables) - 1), true
}
