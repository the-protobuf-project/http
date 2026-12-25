// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"errors"
	"fmt"
	"strings"

	"github.com/the-protobuf-project/kiln/abi/go/irv1"
	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/bind"
	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/graph"
	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/httprule"
	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/model"
)

// errNoBody is the refusal of a client-streaming rule with no body.
var errNoBody = errors.New("a client-streaming or bidirectional rule must declare a body (README 6.4.6): its messages would carry nothing")

// service builds one service of the file at path, with every method.
func service(gr *graph.Graph, path string, s *irv1.Service) (model.Service, error) {
	svc := model.Service{FullName: s.Name, File: path}
	for i := range s.Methods {
		m, err := method(gr, path, &s.Methods[i])
		if err != nil {
			return model.Service{}, fmt.Errorf("%s: %w", s.Methods[i].Name, err)
		}
		svc.Methods = append(svc.Methods, m)
	}
	return svc, nil
}

// method builds one method and every binding declared over it. A method with
// no rule is legal: it is not exposed over HTTP, and keeps no bindings.
func method(gr *graph.Graph, path string, md *irv1.Method) (model.Method, error) {
	m := model.Method{
		Name:         md.Name[strings.LastIndex(md.Name, ".")+1:],
		FullName:     md.Name,
		ServerStream: md.ServerStreaming,
		ClientStream: md.ClientStreaming,
		Response:     md.Output,
	}
	if len(md.HTTP) > 0 {
		rules, err := bind.Flatten(md.HTTP)
		if err != nil {
			return m, err
		}
		in, out, err := messages(gr, md)
		if err != nil {
			return m, err
		}
		for i, r := range rules {
			source := fmt.Sprintf("%s binding %d", md.Name, i)
			b, err := binding(gr, r, in, out, source)
			if err != nil {
				return m, fmt.Errorf("binding %d (%s %s): %w", i, r.Method, r.Path, err)
			}
			// A stream of requests is served over WebSocket, where each
			// message is what the HTTP body would be (README 6.4.6).
			if md.ClientStreaming && b.Body == nil {
				return m, fmt.Errorf("binding %d (%s %s): %w", i, r.Method, r.Path, errNoBody)
			}
			m.Bindings = append(m.Bindings, b)
		}
	}
	var err error
	m.Pattern, m.Mutating, err = classify(gr, path, md.Name)
	return m, err
}

// messages are the request and the response message of md.
func messages(gr *graph.Graph, md *irv1.Method) (in, out *irv1.Message, err error) {
	for _, p := range []struct {
		full string
		dst  **irv1.Message
	}{{md.Input, &in}, {md.Output, &out}} {
		m, ok, err := gr.Message(p.full)
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			return nil, nil, fmt.Errorf("kiln's graph has no message %s", p.full)
		}
		*p.dst = m
	}
	return in, out, nil
}

// binding compiles one rule against its request and response messages.
func binding(gr *graph.Graph, r bind.Rule, in, out *irv1.Message, source string) (model.Binding, error) {
	tmpl, err := httprule.Parse(r.Path)
	if err != nil {
		return model.Binding{}, err
	}
	route, err := httprule.Compile(tmpl)
	if err != nil {
		return model.Binding{}, err
	}
	route.HTTPMethod = r.Method
	route.Source = source

	if err := bind.PathVars(gr, in, route); err != nil {
		return model.Binding{}, err
	}
	body, err := bind.Body(gr, in, r.Body)
	if err != nil {
		return model.Binding{}, err
	}
	if err := bind.ResponseBody(gr, out, r.ResponseBody); err != nil {
		return model.Binding{}, err
	}
	return model.Binding{
		HTTPMethod: r.Method,
		Verb:       tmpl.Verb,
		Route:      route,
		Body:       body,
		Source:     source,
	}, nil
}
