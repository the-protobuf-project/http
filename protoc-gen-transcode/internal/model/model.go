// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

// Package model is what both renderers (Rust and Go) read: the services of
// the requested files with their HTTP bindings, built once from kiln's graph
// and facts. Two renderers that read one Model cannot describe different APIs.
//
// This file holds the types only; the code that builds a Model comes later.
package model

import "github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/httprule"

// Model is the whole input of a renderer.
type Model struct {
	// Domain is the API error domain, stamped into every AIP-193 ErrorInfo.
	Domain string

	// Version is the plugin build version, written into every file header.
	Version string

	// Services are the services of the files to generate, in declaration order.
	Services []Service

	// Statuses are the status tables the methods index into (Method.Status).
	// Entry 0 is the mapping of every method that has no table of its own. An
	// empty list means the defaults of README 5.2 and 6.4.8, see [DefaultStatuses].
	Statuses []StatusTable

	// StatusHeaders is whether non-streaming responses carry Grpc-Status and
	// Grpc-Status-Name (README 5.2). The builder sets it to true.
	StatusHeaders bool

	// ChannelPath is the path of the WebSocket channel endpoint (README 6.5),
	// empty when the API has none.
	ChannelPath string

	// Diags are the advisory findings of the build, such as a shadowed route.
	// They are reported on stderr; they do not fail the build.
	Diags []Diagnostic
}

// Service is one proto service.
type Service struct {
	// FullName is the fully-qualified proto name, e.g. "music.v1.ArtistService".
	FullName string

	// File is the path of the proto file that declares the service.
	File string

	// Methods are the methods in declaration order. A method with no binding is
	// kept here; a renderer skips it, since it is not exposed over HTTP.
	Methods []Method
}

// Method is one RPC.
type Method struct {
	// Name is the RPC's own name, e.g. "GetArtist".
	Name string

	// FullName is the fully-qualified proto method name, which a tracing span
	// and an ErrorInfo's metadata report.
	FullName string

	// Pattern is the AIP classification, spelled as the runtimes spell it:
	// "Get", "BatchCreate", "Custom".
	Pattern string

	// Mutating is whether the method changes state, derived from its AIP
	// pattern rather than from its name.
	Mutating bool

	// ServerStream is whether the method streams its response.
	ServerStream bool

	// ClientStream is whether the method streams its request. Such a method is
	// served over WebSocket only (README 6.4), and every binding of it has a body.
	ClientStream bool

	// Response is the full name of the response message, which the guard rail
	// of a 204 success reads (README 5.2).
	Response string

	// Success is the success status override (README 5.2, 5.5); 0 means none.
	Success uint16

	// Status is the index of the method's table in Model.Statuses.
	Status uint8

	// Bindings are the HTTP bindings: the primary first, then each
	// additional_bindings entry.
	Bindings []Binding
}

// Binding is one google.api.http rule of a method.
type Binding struct {
	// HTTPMethod is "GET", "POST", and so on.
	HTTPMethod string

	// Verb is the custom verb of the path, such as "cancel" of ":cancel"; empty
	// when there is none.
	Verb string

	// Route is the compiled path template.
	Route *httprule.Route

	// Body says which part of the request the HTTP body carries; nil when the
	// rule has no body.
	Body *Body

	// Source names the rule for diagnostics, e.g.
	// "library.v1.LibraryService.GetBook binding 0".
	Source string
}

// Body is the body selector of a binding.
type Body struct {
	// Wildcard is true for body: "*", the whole request message.
	Wildcard bool

	// FieldJSON is the JSON name of the one request field the body carries; empty
	// when Wildcard is set.
	FieldJSON string
}

// Diagnostic is one advisory finding.
type Diagnostic struct {
	// Rule is the rule that raised it, e.g. "route" or "aip".
	Rule string

	// Subject is what it is about, such as a method or a route.
	Subject string

	// Message is the finding in one sentence.
	Message string
}
