// Command goldencheck proves the strings protoc-gen-olddump says the old targets
// pass to naming.PascalGo and naming.ScreamingSnake are the ones that built the
// baseline's goldens: for every bound route of every case it rebuilds the match
// and capture identifiers of both targets from the dump and looks for each in
// the case's golden/ (NAME_go for Go, NAME_rust for Rust). Exit 1 on a miss.
// A language whose NAME_lang/golden directory does not exist is skipped for that
// case and counted (a case may have no Go twin); a golden that exists must hold
// every identifier.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"example.invalid/baseline-tools/internal/dump"
)

func main() {
	work := flag.String("work", "", "directory with one subdirectory per case")
	testdata := flag.String("testdata", "", "protoc-gen-http/testdata")
	flag.Parse()
	entries, err := os.ReadDir(*work)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	checked, missed, noGolden, noGo, noRust := 0, 0, 0, 0, 0
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(*work, e.Name(), "old.json"))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		var old dump.Old
		if err := json.Unmarshal(data, &old); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		gold := map[string]string{}
		has := map[string]bool{}
		for _, lang := range []string{"go", "rust"} {
			dir := filepath.Join(*testdata, e.Name()+"_"+lang, "golden")
			if st, err := os.Stat(dir); err == nil && st.IsDir() {
				has[lang] = true
				gold[lang] = readAll(dir)
			}
		}
		switch {
		case !has["go"] && !has["rust"]:
			noGolden++
			continue
		case !has["go"]:
			noGo++
		case !has["rust"]:
			noRust++
		}
		for where, ids := range idents(old.Calls) {
			for _, id := range ids {
				if !has[id.lang] {
					continue
				}
				checked++
				if !strings.Contains(gold[id.lang], id.text) {
					missed++
					fmt.Printf("MISS %s %s %s: %s not in golden\n", e.Name(), id.lang, where, id.text)
				}
			}
		}
		for _, m := range old.Methods {
			if has["go"] && len(m.Bindings) > 0 {
				checked++
				if !strings.Contains(gold["go"], "Method"+pascalOf(old.Calls, m.FullName)) {
					missed++
					fmt.Printf("MISS %s go %s: method constant not in golden\n", e.Name(), m.FullName)
				}
			}
		}
	}
	fmt.Printf("goldencheck: %d identifiers checked, %d missed, %s without golden, %s without a Go golden, %s without a Rust golden\n",
		checked, missed, plural(noGolden), plural(noGo), plural(noRust))
	if missed > 0 {
		os.Exit(1)
	}
}

func plural(n int) string {
	if n == 1 {
		return "1 case"
	}
	return fmt.Sprintf("%d cases", n)
}

type ident struct{ lang, text string }

// idents rebuilds, per route (Where "FullName#index"), the identifiers the two
// targets derive from the calls: match, captureIdent (Go: PascalGo of each word,
// concatenated, after "match" or "capture"; Rust: ScreamingSnake of each word,
// joined with "_", after "M_" or "CAP_").
func idents(calls []dump.Call) map[string][]ident {
	parts := map[string]map[string][]string{} // where -> origin -> outputs
	for _, c := range calls {
		if !strings.Contains(c.Where, "#") {
			continue
		}
		if parts[c.Where] == nil {
			parts[c.Where] = map[string][]string{}
		}
		parts[c.Where][c.Origin] = append(parts[c.Where][c.Origin], c.Output)
	}
	out := map[string][]ident{}
	for where, p := range parts {
		out[where] = append(out[where], ident{"go", "match" + strings.Join(p["go:match"], "")})
		out[where] = append(out[where], ident{"rust", "M_" + strings.Join(p["rust:match"], "_")})
		if len(p["go:capture"]) > 0 {
			out[where] = append(out[where], ident{"go", "capture" + strings.Join(append(p["go:capture"], p["go:span"]...), "")})
			out[where] = append(out[where], ident{"rust", "CAP_" + strings.Join(append(p["rust:capture"], p["rust:span"]...), "_")})
		}
	}
	return out
}

func pascalOf(calls []dump.Call, full string) string {
	for _, c := range calls {
		if c.Origin == "go:method" && c.Where == full {
			return c.Output
		}
	}
	return "?"
}

func readAll(dir string) string {
	var b strings.Builder
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if data, err := os.ReadFile(p); err == nil {
				b.Write(data)
			}
		}
		return nil
	})
	return b.String()
}
