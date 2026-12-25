// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"regexp"

	"go.yaml.in/yaml/v3"
)

// channelPath is the shape of websocket.channels: a literal path with no
// trailing slash. The runtimes compare it with a request's path as it arrives,
// so a character that a client may percent-encode or not is refused.
var channelPath = regexp.MustCompile(`^(/[A-Za-z0-9._~-]+)+$`)

// websocket reads the websocket map: the path of the channel endpoint.
func (c *Config) websocket(n *yaml.Node) error {
	list, err := c.entries("websocket", n, "channels")
	if err != nil {
		return err
	}
	for _, p := range list {
		if p.val.Tag != "!!str" || !channelPath.MatchString(p.val.Value) {
			return c.Fail("websocket.channels", describe(p.val), "must be a literal path such as /v1/channels: segments of letters, digits, \"-\", \".\", \"_\" and \"~\", with no trailing slash")
		}
		c.Channels = p.val.Value
	}
	return nil
}
