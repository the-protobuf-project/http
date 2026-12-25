// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"fmt"
	"strings"

	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/config"
	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/httprule"
	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/model"
)

// applyChannels sets the path of the channel endpoint (README 6.5.1). A binding
// that matches the path, whatever its HTTP method, is refused: the endpoint is
// looked up first, so it would hide the binding without a word.
func applyChannels(m *model.Model, c *config.Config, routes []*httprule.Route) error {
	if c.Channels == "" {
		return nil
	}
	segments := strings.Split(strings.TrimPrefix(c.Channels, "/"), "/")
	for _, r := range routes {
		if _, ok := r.MatchPath(segments, ""); ok {
			return c.Fail("websocket.channels", c.Channels, fmt.Sprintf("%s %q (%s) matches this path; the channel endpoint would hide it", r.HTTPMethod, r.Template.Raw, r.Source))
		}
	}
	m.ChannelPath = c.Channels
	return nil
}
