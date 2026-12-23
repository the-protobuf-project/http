// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package httpcmd

import (
	"bytes"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

// TestResponseDeclares: the response says proto3 optional and editions are
// supported, and the range is proto2 to edition 2024, even when generate
// fails.
func TestResponseDeclares(t *testing.T) {
	req, err := proto.Marshal(&pluginpb.CodeGeneratorRequest{Parameter: proto.String("domain=a.b")})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := options.Serve(bytes.NewReader(req), &out, generate); err != nil {
		t.Fatal(err)
	}
	var resp pluginpb.CodeGeneratorResponse
	if err := proto.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	want := uint64(pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL | pluginpb.CodeGeneratorResponse_FEATURE_SUPPORTS_EDITIONS)
	if got := resp.GetSupportedFeatures(); got&want != want {
		t.Errorf("supported features = %d, want %d set", got, want)
	}
	if got := descriptorpb.Edition(resp.GetMinimumEdition()); got != descriptorpb.Edition_EDITION_PROTO2 {
		t.Errorf("minimum edition = %v, want PROTO2", got)
	}
	if got := descriptorpb.Edition(resp.GetMaximumEdition()); got != descriptorpb.Edition_EDITION_2024 {
		t.Errorf("maximum edition = %v, want 2024", got)
	}
	if resp.GetError() == "" {
		t.Error("generate should report that the renderers are not built yet")
	}
}
