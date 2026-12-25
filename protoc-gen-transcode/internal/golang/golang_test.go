package golang

import (
	"bytes"
	"go/parser"
	"go/token"
	"testing"

	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/httprule"
	"github.com/the-protobuf-project/transcode/protoc-gen-transcode/internal/model"
)

// sample builds a small model by hand: one binding with a body and a capture,
// one with a custom verb, and one unbound method that must be skipped.
func sample() *model.Model {
	bind := func(verb, tmpl, src string, body *model.Body) model.Binding {
		r := httprule.MustCompile(tmpl)
		r.HTTPMethod, r.Source = verb, src
		return model.Binding{HTTPMethod: verb, Verb: r.Verb, Route: r, Body: body, Source: src}
	}
	return &model.Model{
		Domain:  "music.example.com",
		Version: "test",
		Services: []model.Service{{
			FullName: "music.v1.ArtistService",
			File:     "music/v1/artist.proto",
			Methods: []model.Method{
				{Name: "GetArtist", FullName: "music.v1.ArtistService.GetArtist", Pattern: "Get",
					Bindings: []model.Binding{bind("GET", "/v1/{name=artists/*}", "get", nil)}},
				{Name: "CreateArtist", FullName: "music.v1.ArtistService.CreateArtist", Pattern: "Create", Mutating: true,
					Bindings: []model.Binding{bind("POST", "/v1/artists", "create", &model.Body{Wildcard: true})}},
				{Name: "Cancel", FullName: "music.v1.ArtistService.Cancel", Pattern: "Custom", Mutating: true,
					Bindings: []model.Binding{bind("POST", "/v1/{name=artists/*}:cancel", "cancel", &model.Body{FieldJSON: "reason"})}},
				{Name: "Internal", FullName: "music.v1.ArtistService.Internal", Pattern: "Custom"},
			},
		}},
	}
}

func TestRendersOneFilePerTransport(t *testing.T) {
	files, err := Generate(sample(), "out/", "music")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"out/http.go", "out/websocket.go"}
	if len(files) != len(want) {
		t.Fatalf("got %d files, want %d", len(files), len(want))
	}
	for i, f := range files {
		if f.Name != want[i] || len(f.Content) == 0 {
			t.Errorf("file %d = %q (%d bytes), want %q", i, f.Name, len(f.Content), want[i])
		}
	}
}

func TestOutputParses(t *testing.T) {
	files, err := Generate(sample(), "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if _, err := parser.ParseFile(token.NewFileSet(), f.Name, f.Content, parser.AllErrors); err != nil {
			t.Errorf("%s: %v", f.Name, err)
		}
	}
}

func TestTwoRunsAgree(t *testing.T) {
	a, err := Generate(sample(), "", "")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Generate(sample(), "", "")
	for i := range a {
		if !bytes.Equal(a[i].Content, b[i].Content) {
			t.Errorf("%s differs between runs", a[i].Name)
		}
	}
}

func TestEmptyModelEmitsNothing(t *testing.T) {
	files, err := Generate(&model.Model{}, "", "")
	if err != nil || files != nil {
		t.Errorf("got %v, %v; want nothing", files, err)
	}
}
