package golang

// view.go adapts the shared route-table view into the data a Go template
// renders. Naming and ordering are the table package's decisions; what is left
// here is Go spelling.

import (
	"fmt"

	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/model"
	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/table"
)

// newFile builds the view for a model.
func newFile(m *model.Model, pkg string) (*fileData, error) {
	entries := table.Entries(m)
	table.Sort(entries)
	methods, index := table.Methods(m)

	data := &fileData{
		Banner:  banner(m.Version, table.Sources(m)),
		Package: pkg,
		Domain:  m.Domain,
		Codecs:  defaultCodecs(),
	}
	statuses, headers := table.Statuses(m)
	data.StatusHeaders = headers
	data.ChannelPath = m.ChannelPath
	for _, s := range statuses {
		data.Statuses = append(data.Statuses, statusData{
			HTTP: table.Numbers(s.HTTP[:]), Close: table.Numbers(s.Close[:]),
		})
	}
	for _, method := range methods {
		data.Methods = append(data.Methods, methodData{
			Const:        methodConst(method.Name),
			FullName:     method.FullName,
			Service:      method.Service,
			Name:         method.Name,
			Doc:          method.Doc,
			Pattern:      "Pattern" + method.Pattern,
			Mutating:     method.Mutating,
			ServerStream: method.ServerStream,
			ClientStream: method.ClientStream,
			Success:      method.Success,
			Status:       method.Status,
			Index:        method.Index,
		})
	}

	matches := table.NewDedup()
	captures := table.NewDedup()
	seenMatch := map[string]bool{}
	seenCapture := map[string]bool{}

	for _, entry := range entries {
		route := entry.Binding.Route

		matchName := matches.Add(table.MatchKey(route), matchIdent(route))
		if !seenMatch[matchName] {
			seenMatch[matchName] = true
			data.Matches = append(data.Matches, matchData{
				Ident:    matchName,
				Doc:      table.Shape(route),
				Segments: renderSegments(route),
			})
		}

		captureName := "noCaptures"
		if len(route.Captures) > 0 {
			captureName = captures.Add(table.CaptureKey(route), captureIdent(route))
			if !seenCapture[captureName] {
				seenCapture[captureName] = true
				data.Captures = append(data.Captures, captureData{
					Ident: captureName,
					Doc:   table.CaptureDoc(route),
					Spans: renderCaptures(route),
				})
			}
		}

		handler, ok := index[entry.Method.FullName]
		if !ok {
			return nil, fmt.Errorf("method %s has bindings but no handler index", entry.Method.FullName)
		}
		data.Routes = append(data.Routes, routeData{
			HTTPMethod:   entry.Binding.HTTPMethod,
			MatchIdent:   matchName,
			CaptureIdent: captureName,
			Verb:         entry.Binding.Verb,
			Template:     entry.Binding.Route.Template.Raw,
			Body:         entry.Binding.Body != nil,
			Handler:      data.Methods[handler].Const,
		})
	}
	return data, nil
}

// defaultCodecs returns the codec registry, JSON first so it is the default.
func defaultCodecs() []codecData {
	return []codecData{{
		Name:       "json",
		MediaTypes: []string{"application/json"},
		Framing:    "JSONArray",
		Index:      0,
	}}
}
