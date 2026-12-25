// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package httpcmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/the-protobuf-project/kiln/abi/go/plugintest"
)

// refused are the cases of _errors that this plugin no longer refuses (see
// _baseline/ACCEPTED), so they generate: paths= is accepted and ignored and
// go_package is not read (the old text came from protogen), and a nested
// additional_bindings is lost with kiln's graph (kiln issue pending). When
// kiln restores it, rule-nested-additional leaves this list.
var refused = map[string]bool{"param-no-go-package": true, "param-paths-bogus": true, "rule-nested-additional": true}

// The stored texts are the old plugin's, under its name before the project was
// renamed (_baseline/ACCEPTED 11).
//
// ownText is what its flag set said, as protogen printed it, and
// the response now carries without the prefix.
const ownText = "protoc-gen-http: "

// stored returns the message the old plugin gave for a case: the text of
// _errors/NAME/error after "--http_out: ", up to the "protoc exit" line.
func stored(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "error"))
	if err != nil {
		t.Fatal(err)
	}
	text, ok := strings.CutPrefix(string(data), "--http_out: ")
	if !ok {
		text = strings.TrimPrefix(string(data), ownText)
	}
	text, _, _ = strings.Cut(text, "\nprotoc exit=")
	text, _, _ = strings.Cut(text, "\n--http_out: ") // protoc's own line after a plugin's exit 1
	return strings.TrimSuffix(text, "\n")
}

// rejected holds a target-go-* message to the stored one: Go refused the file,
// and the file has every line that the stored matches.go has after its import.
// The file is http.go now, so its name, the positions and the other lines differ
// (_baseline/ACCEPTED 9). It returns the first thing missing, or "".
func rejected(want, got string) string {
	if !strings.HasPrefix(got, "target go: http.go: ") || !strings.Contains(got, ": emitted invalid Go: ") {
		return "target go: http.go: ... emitted invalid Go"
	}
	_, body, _ := strings.Cut(want, "transcode-go/route\"\n")
	have := map[string]bool{}
	for _, l := range strings.Split(got, "\n") {
		have[l] = true
	}
	for _, l := range strings.Split(body, "\n") {
		if !have[l] {
			return l
		}
	}
	if body == "" {
		return "a stored file"
	}
	return ""
}

// TestErrors: every case of _errors ends with the text the old plugin gave,
// through the response, under kiln and detached. The parameter errors keep
// their wording; the target-go-* ones are compared by rejected.
func TestErrors(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join(testdata, "_errors", "*"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("the cases of _errors: %v, %v", dirs, err)
	}
	for _, dir := range dirs {
		name := filepath.Base(dir)
		t.Run(name, func(t *testing.T) {
			param, err := os.ReadFile(filepath.Join(dir, "params"))
			if err != nil {
				t.Fatal(err)
			}
			req := plugintest.Request(t, filepath.Join(dir, "proto"), strings.TrimSpace(string(param)))
			for kind, r := range map[string][]byte{"kiln": req, "detached": plugintest.Detach(t, req)} {
				resp, _ := run(t, r)
				got := resp.GetError()
				if refused[name] {
					if got != "" || len(resp.GetFile()) == 0 {
						t.Errorf("%s: error %q and %d files, want files and no error", kind, got, len(resp.GetFile()))
					}
					continue
				}
				if !strings.HasPrefix(name, "target-go-") {
					if want := stored(t, dir); got != want {
						t.Errorf("%s: error %q, want %q", kind, got, want)
					}
					continue
				}
				if missing := rejected(stored(t, dir), got); missing != "" {
					t.Errorf("%s: the error does not have %q:\n%s", kind, missing, got)
				}
			}
		})
	}
}
