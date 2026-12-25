// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

// Package build makes the one model both renderers read, from kiln's graph and
// facts. It ports what protokit v1.4.3 service.Build did for HTTP: bindings in
// kiln's order, their checks, and the route table analysis; the AIP class of a
// method comes from kiln's facts instead of a guess from its name.
//
// It reads per file: the graph and the facts of each file to generate, and of
// an imported file only when a field type leads into it.
package build

import (
	"fmt"

	"github.com/the-protobuf-project/kiln/abi/go/plugin"
	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/config"
	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/graph"
	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/httprule"
	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/model"
)

// Model builds the model of the files g generates. The first problem that
// makes a binding unusable is the error; a shadowed route is a Diagnostic of
// the model, which does not fail the build. configPath is the http.yaml of
// README 5.5, relative to the working directory; empty means none.
func Model(g *plugin.Gen, domain, version, configPath string) (*model.Model, error) {
	gr := graph.New(g)
	files, err := gr.Generate()
	if err != nil {
		return nil, err
	}

	m := &model.Model{
		Domain:        domain,
		Version:       version,
		Statuses:      model.DefaultStatuses(),
		StatusHeaders: true,
	}
	var routes []*httprule.Route
	for _, f := range files {
		for i := range f.Services {
			svc, err := service(gr, f.Name, &f.Services[i])
			if err != nil {
				return nil, err
			}
			for _, method := range svc.Methods {
				for _, b := range method.Bindings {
					routes = append(routes, b.Route)
				}
			}
			m.Services = append(m.Services, svc)
		}
	}

	diags, err := conflicts(routes)
	if err != nil {
		return nil, err
	}
	if err := streamConflicts(m); err != nil {
		return nil, err
	}
	m.Diags = diags
	if configPath == "" {
		return m, nil
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		return nil, err
	}
	if err := applyConfig(m, cfg); err != nil {
		return nil, err
	}
	if err := applyChannels(m, cfg, routes); err != nil {
		return nil, err
	}
	return m, nil
}

// conflicts fails on an ambiguous route table and reports each shadowed route.
// Nothing sees the whole table but this step: no single method can.
func conflicts(routes []*httprule.Route) ([]model.Diagnostic, error) {
	if found := httprule.Conflicts(routes); len(found) > 0 {
		return nil, fmt.Errorf("%w", found[0])
	}
	// Shadowing is legal and often intentional, but a route that can never be
	// reached looks exactly like a route that was written wrong.
	var diags []model.Diagnostic
	for _, s := range httprule.Shadowed(routes) {
		diags = append(diags, model.Diagnostic{
			Rule:    "route",
			Subject: s.Loser.Source,
			Message: fmt.Sprintf(
				"%s %q is shadowed by %s %q; %q reaches the latter",
				s.Loser.HTTPMethod, s.Loser.Template.Raw,
				s.Winner.HTTPMethod, s.Winner.Template.Raw,
				s.Example,
			),
		})
	}
	return diags, nil
}
