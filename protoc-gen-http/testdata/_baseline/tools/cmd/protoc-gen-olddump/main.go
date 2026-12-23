// Command protoc-gen-olddump is a protoc plugin that builds the service IR the
// way the old protoc-gen-http does (protokit service.Build, Domain "d", see
// plugin/ir/model.go of origin/main a5afefe) and writes old.json: per method
// its pattern, mutating, server stream and bindings, and every string the old Go
// and Rust targets pass to naming.PascalGo and naming.ScreamingSnake.
package main

import (
	"encoding/json"
	"fmt"

	"example.invalid/baseline-tools/internal/dump"
	"example.invalid/baseline-tools/internal/words"
	"github.com/the-protobuf-project/protokit/naming"
	"github.com/the-protobuf-project/protokit/service"
	"google.golang.org/protobuf/compiler/protogen"
)

func main() {
	protogen.Options{}.Run(func(gen *protogen.Plugin) error {
		ir, err := service.Build(gen, service.Options{Domain: "d"})
		if err != nil {
			return err
		}
		out := dump.Old{Methods: []dump.Method{}, Calls: []dump.Call{}}
		for _, svc := range ir.Services {
			for _, m := range svc.Methods {
				out.Methods = append(out.Methods, method(svc, m))
				if len(m.Bindings) > 0 {
					out.Calls = append(out.Calls, calls(m)...)
				}
			}
		}
		data, err := json.MarshalIndent(out, "", "  ")
		if err != nil {
			return err
		}
		_, err = gen.NewGeneratedFile("old.json", "").Write(append(data, '\n'))
		return err
	})
}

func method(svc *service.Service, m *service.Method) dump.Method {
	dm := dump.Method{
		Service: svc.FullName, Name: m.Name, FullName: m.FullName,
		Pattern: m.Pattern.String(), Mutating: m.Mutating, ServerStream: m.ServerStream,
		Bindings: []dump.Binding{},
	}
	for _, b := range m.Bindings {
		db := dump.Binding{
			Index: b.Index, HTTPMethod: b.HTTPMethod, Raw: b.Template.Raw,
			Verb: b.Verb, Source: b.Route.Source,
		}
		if b.Body != nil {
			if b.Body.Wildcard {
				db.Body, db.BodyProto = "*", "*"
			} else {
				db.Body, db.BodyProto = b.Body.Field.JSON, fieldProto(b.Body.Field)
			}
		}
		if b.ResponseBody != nil {
			db.ResponseBody, db.ResponseBodyProto = b.ResponseBody.JSON, fieldProto(b.ResponseBody)
		}
		dm.Bindings = append(dm.Bindings, db)
	}
	return dm
}

func fieldProto(f *service.FieldPath) string {
	s := ""
	for i, p := range f.Proto {
		if i > 0 {
			s += "."
		}
		s += p
	}
	return s
}

// calls lists what the targets pass for one bound method, in the order the
// targets pass it. The Go target (target/golang/idents.go) calls PascalGo on the
// method name (methodConst) and on every word of matchIdent and captureIdent,
// where captureIdent adds "to" between the span's two numbers. The Rust target
// (target/rust/idents.go) calls ScreamingSnake on every word of both. Both
// build a capture ident only for a route with captures (view.go).
func calls(m *service.Method) []dump.Call {
	var out []dump.Call
	add := func(fn, origin, in, where string) {
		o := ""
		if fn == "PascalGo" {
			o = naming.PascalGo(in)
		} else {
			o = naming.ScreamingSnake(in)
		}
		out = append(out, dump.Call{Func: fn, Origin: origin, Input: in, Output: o, Where: where})
	}
	add("PascalGo", "go:method", m.Name, m.FullName)
	for _, b := range m.Bindings {
		where := fmt.Sprintf("%s#%d", m.FullName, b.Index)
		r := b.Route
		for _, w := range words.MatchWords(r) {
			add("PascalGo", "go:match", w, where)
		}
		for _, w := range words.MatchWords(r) {
			add("ScreamingSnake", "rust:match", w, where)
		}
		if len(r.Captures) == 0 {
			continue
		}
		for _, w := range words.CaptureWords(r) {
			add("PascalGo", "go:capture", w, where)
			add("ScreamingSnake", "rust:capture", w, where)
		}
		span := words.SpanWords(r)
		if len(span) == 2 {
			add("PascalGo", "go:span", span[0], where)
			add("PascalGo", "go:span", "to", where)
			add("PascalGo", "go:span", span[1], where)
		}
		for _, w := range span {
			add("ScreamingSnake", "rust:span", w, where)
		}
	}
	return out
}
