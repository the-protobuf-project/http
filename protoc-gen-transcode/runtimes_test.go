package main

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The runtimes (transcode-go, transcode-rs) must not depend on the generator
// side: kiln, protokit or the plugin. This makes that check with the standard
// library alone; scripts/runtime-deps.sh makes it from the build tools' view.

// bannedGo lists Go module or package paths a runtime must not use; a path
// below one of them is banned too.
var bannedGo = []string{
	"github.com/the-protobuf-project/kiln",
	"github.com/the-protobuf-project/protokit",
	"github.com/the-protobuf-project/transcode/protoc-gen-transcode",
	"github.com/the-protobuf-project/http", // The repository's name before: the old plugin.
}

// bannedCrates are the name prefixes a Rust dependency must not have.
var bannedCrates = []string{"kiln", "protokit", "protoc-gen-transcode", "protoc-gen-http"}

// goBanned reports whether the Go path p is a banned one or below one.
func goBanned(p string) bool {
	for _, b := range bannedGo {
		if p == b || strings.HasPrefix(p, b+"/") {
			return true
		}
	}
	return false
}

// crateBanned reports whether the crate name n starts with a banned prefix.
func crateBanned(n string) bool {
	for _, b := range bannedCrates {
		if strings.HasPrefix(n, b) {
			return true
		}
	}
	return false
}

// checkRuntimes returns one message for each banned dependency below root, the
// repository directory that holds transcode-go and transcode-rs.
func checkRuntimes(root string) []string {
	var bad []string
	bad = append(bad, checkGoSources(filepath.Join(root, "transcode-go"))...)
	bad = append(bad, checkGoMod(filepath.Join(root, "transcode-go", "go.mod"))...)
	manifests, _ := filepath.Glob(filepath.Join(root, "transcode-rs", "*", "Cargo.toml"))
	for _, m := range append(manifests, filepath.Join(root, "Cargo.toml")) {
		bad = append(bad, checkCargo(m)...)
	}
	return bad
}

// checkGoSources parses the imports of every .go file below dir.
func checkGoSources(dir string) []string {
	var bad []string
	fset := token.NewFileSet()
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			bad = append(bad, path+": "+err.Error())
			return nil
		}
		for _, imp := range f.Imports {
			if p, err := strconv.Unquote(imp.Path.Value); err == nil && goBanned(p) {
				bad = append(bad, path+" imports "+p)
			}
		}
		return nil
	})
	return bad
}

// checkGoMod reads the require lines of a go.mod, block and single form.
func checkGoMod(path string) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return []string{path + ": " + err.Error()}
	}
	var bad []string
	inBlock := false
	for _, line := range strings.Split(string(data), "\n") {
		line, _, _ = strings.Cut(line, "//")
		f := strings.Fields(line)
		switch {
		case len(f) == 0:
		case f[0] == "require" && len(f) > 1 && f[1] == "(":
			inBlock = true
		case inBlock && f[0] == ")":
			inBlock = false
		case inBlock:
			if goBanned(f[0]) {
				bad = append(bad, path+" requires "+f[0])
			}
		case f[0] == "require" && len(f) > 1 && goBanned(f[1]):
			bad = append(bad, path+" requires "+f[1])
		}
	}
	return bad
}

var (
	tableRe   = regexp.MustCompile(`^\[+\s*([^\]]+?)\s*\]+`)
	keyRe     = regexp.MustCompile(`^([A-Za-z0-9_.-]+)\s*=`)
	renameRe  = regexp.MustCompile(`package\s*=\s*"([^"]+)"`)
	depTableR = regexp.MustCompile(`(^|\.)(dev-|build-)?dependencies(\.(.+))?$`)
)

// checkCargo reads the dependency names in a Cargo.toml: the dependencies,
// dev-dependencies, build-dependencies and workspace.dependencies tables,
// target-specific ones too, both "name = ..." and "[dependencies.name]". A
// dependency renamed with package = "x" is checked under both names.
func checkCargo(path string) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return []string{path + ": " + err.Error()}
	}
	var bad []string
	flag := func(n string) {
		if crateBanned(n) {
			bad = append(bad, path+" depends on crate "+n)
		}
	}
	inDeps, sub := false, false
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if m := tableRe.FindStringSubmatch(line); m != nil && !strings.Contains(line, "=") {
			sm := depTableR.FindStringSubmatch(m[1])
			inDeps, sub = sm != nil, sm != nil && sm[4] != ""
			if sub {
				flag(sm[4])
			}
			continue
		}
		if !inDeps {
			continue
		}
		if r := renameRe.FindStringSubmatch(line); r != nil {
			flag(r[1])
		}
		if m := keyRe.FindStringSubmatch(line); m != nil && !sub {
			flag(m[1])
		}
	}
	return bad
}

// TestRuntimesDoNotDependOnGenerator fails if transcode-go or transcode-rs
// depends on kiln, protokit or the plugin.
func TestRuntimesDoNotDependOnGenerator(t *testing.T) {
	root := ".."
	for _, d := range []string{"transcode-go", "transcode-rs"} {
		if st, err := os.Stat(filepath.Join(root, d)); err != nil || !st.IsDir() {
			t.Skipf("%s is not next to protoc-gen-transcode (a Bazel sandbox?); skipping", d)
		}
	}
	for _, msg := range checkRuntimes(root) {
		t.Error(msg)
	}
}

// TestRuntimeCheckCanFail plants a banned dependency in a copy of the layout
// and shows the check names each one.
func TestRuntimeCheckCanFail(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		} else if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("transcode-go/go.mod", "module m\nrequire (\n\tgithub.com/the-protobuf-project/protokit v1.4.3 // indirect\n)\n")
	write("transcode-go/a/a.go", "package a\n\nimport _ \"github.com/the-protobuf-project/http/plugin/config\"\n")
	write("transcode-rs/x/Cargo.toml", "[dependencies]\nkiln-abi = { version = \"1\" }\n[dev-dependencies.protokit-rs]\nversion = \"1\"\n")
	write("Cargo.toml", "[workspace.dependencies]\nfoo = { package = \"protoc-gen-transcode\", version = \"1\" }\nserde = \"1\"\n")
	got := strings.Join(checkRuntimes(root), "\n")
	for _, want := range []string{"requires github.com/the-protobuf-project/protokit", "imports github.com/the-protobuf-project/http/plugin/config", "crate kiln-abi", "crate protokit-rs", "crate protoc-gen-transcode"} {
		if !strings.Contains(got, want) {
			t.Errorf("check did not report %q; got:\n%s", want, got)
		}
	}
	if strings.Contains(got, "serde") {
		t.Errorf("serde reported:\n%s", got)
	}
}
