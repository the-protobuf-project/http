// Command compare reads, for every case under -work, old.json (from
// protoc-gen-olddump) and ir.json and facts.json (from kiln --emit), and writes
// classify.txt, bindings.txt and naming.json into -out. It measures; it does not
// decide. The same input gives the same bytes.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"encoding/json"

	"example.invalid/baseline-tools/internal/dump"
	"example.invalid/baseline-tools/internal/kiln"
)

// caseData is one case with both sides loaded.
type caseData struct {
	Name string
	Old  dump.Old
	Kiln *kiln.Case
}

func main() {
	work := flag.String("work", "", "directory with one subdirectory per case")
	out := flag.String("out", "", "directory to write classify.txt, bindings.txt and naming.json to")
	flag.Parse()
	if *work == "" || *out == "" {
		fmt.Fprintln(os.Stderr, "usage: compare -work DIR -out DIR")
		os.Exit(2)
	}
	cases, err := load(*work)
	if err != nil {
		fmt.Fprintln(os.Stderr, "compare:", err)
		os.Exit(1)
	}
	files := map[string]string{
		"classify.txt": classify(cases),
		"bindings.txt": bindings(cases),
	}
	nj, err := namingJSON(cases)
	if err != nil {
		fmt.Fprintln(os.Stderr, "compare:", err)
		os.Exit(1)
	}
	files["naming.json"] = nj
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(*out, name), []byte(text), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "compare:", err)
			os.Exit(1)
		}
	}
}

func load(work string) ([]caseData, error) {
	entries, err := os.ReadDir(work)
	if err != nil {
		return nil, err
	}
	var cases []caseData
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(work, e.Name())
		data, err := os.ReadFile(filepath.Join(dir, "old.json"))
		if err != nil {
			return nil, err
		}
		c := caseData{Name: e.Name()}
		if err := json.Unmarshal(data, &c.Old); err != nil {
			return nil, fmt.Errorf("%s/old.json: %w", e.Name(), err)
		}
		if c.Kiln, err = kiln.Load(dir); err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		cases = append(cases, c)
	}
	sort.Slice(cases, func(i, j int) bool { return cases[i].Name < cases[j].Name })
	return cases, nil
}
