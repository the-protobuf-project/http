// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package build_test

import (
	"path/filepath"
	"testing"
)

// TestStatusTables: the model of status_dedup carries one table for the
// default mapping, one shared by the two methods that give the same override,
// and one for the method that gives another; a method that restates the
// default uses table 0 (README 5.5).
func TestStatusTables(t *testing.T) {
	b := run(t, filepath.Join(testdata, "status_dedup_rust"))
	if b.err != nil {
		t.Fatal(b.err)
	}
	want := map[string]uint8{
		"t.status.v1.Shop.CreateOrder": 1, "t.status.v1.Shop.CancelOrder": 1,
		"t.status.v1.Shop.GetOrder": 2, "t.status.v1.Shop.Chat": 0, "t.status.v1.Shop.Upload": 0,
	}
	for name, m := range methods(b.model) {
		if w, ok := want[name]; ok && m.Status != w {
			t.Errorf("%s: table %d, want %d", name, m.Status, w)
		}
	}
	if n := len(b.model.Statuses); n != 3 {
		t.Fatalf("%d tables, want 3", n)
	}
	if got := b.model.Statuses[1].HTTP[6]; got != 422 {
		t.Errorf("table 1 ALREADY_EXISTS: %d, want 422", got)
	}
	if got := b.model.Statuses[2].HTTP[5]; got != 410 {
		t.Errorf("table 2 NOT_FOUND: %d, want 410", got)
	}
}

// TestStatusSuccess: success reaches the method, and the headers key reaches
// the model.
func TestStatusSuccess(t *testing.T) {
	b := run(t, filepath.Join(testdata, "status_success_rust"))
	if b.err != nil {
		t.Fatal(b.err)
	}
	ms := methods(b.model)
	for name, want := range map[string]uint16{
		"t.status.v1.Shop.CreateOrder": 201, "t.status.v1.Shop.CancelOrder": 204, "t.status.v1.Shop.WatchOrders": 0,
	} {
		if got := ms[name].Success; got != want {
			t.Errorf("%s: success %d, want %d", name, got, want)
		}
	}
	if !b.model.StatusHeaders {
		t.Error("headers off, want on")
	}
	off := run(t, filepath.Join(testdata, "status_headers_off_rust"))
	if off.err != nil || off.model.StatusHeaders {
		t.Errorf("headers: err %v, on %v, want off", off.err, off.model != nil && off.model.StatusHeaders)
	}
}
