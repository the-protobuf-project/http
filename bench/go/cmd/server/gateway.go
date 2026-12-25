// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"io"
	"net/http"

	"github.com/the-protobuf-project/transcode/bench/go/routes"
	"github.com/the-protobuf-project/transcode/transcode-go"
)

// service passes messages through without decoding them, so what is measured is
// the gateway and not protojson, which the plain server does not run either.
type service struct{ feed *hub }

func gateway(feed *hub) http.Handler {
	return transcode.New(routes.NewTable(), routes.NewRegistry(), &service{feed}, routes.Domain)
}

func (s *service) Dispatch(call *transcode.Call) (*transcode.Reply, error) {
	name, err := call.Capture("name")
	if err != nil {
		return nil, err
	}
	return transcode.NewReply(0, item(name)).WithHeader("Content-Type", "application/json"), nil
}

func (s *service) DispatchStream(_ *transcode.Call, out *transcode.Stream) error {
	messages, leave := s.feed.join()
	defer leave()
	for message := range messages {
		if err := out.Send(message); err != nil {
			return err
		}
	}
	return nil
}

func (s *service) DispatchDuplex(_ *transcode.Call, conn *transcode.Duplex) error {
	for {
		message, err := conn.Recv()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := conn.Send(message); err != nil {
			return err
		}
	}
}
