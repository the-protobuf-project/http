// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"testing"

	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/model"
)

// TestIndexRefusesATableItCannotName: the index of a table is 8 bits, so table
// 256 would wrap to 0 and give a method the mapping of another.
func TestIndexRefusesATableItCannotName(t *testing.T) {
	var tables []model.StatusTable
	table := func(n int) model.StatusTable {
		var out model.StatusTable
		out.HTTP[1], out.HTTP[2] = uint16(400+n/100), uint16(400+n%100)
		return out
	}
	for n := range maxTables {
		if got, ok := index(&tables, table(n)); !ok || int(got) != n {
			t.Fatalf("table %d: index %d, %v", n, got, ok)
		}
	}
	if _, ok := index(&tables, table(maxTables)); ok {
		t.Error("table 256 was given an index")
	}
	if got, ok := index(&tables, table(7)); !ok || got != 7 {
		t.Errorf("a known table: index %d, %v; want 7", got, ok)
	}
}
