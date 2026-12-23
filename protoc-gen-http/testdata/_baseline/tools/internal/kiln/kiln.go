// Package kiln reads what kiln 0.4.2 emits for one case: ir-json (streaming and
// the http rules) and facts (aip.method_class and aip.read_only per method).
package kiln

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Rule is one http rule of an ir-json method.
type Rule struct {
	Verb         string `json:"verb"`
	Path         string `json:"path"`
	Body         string `json:"body"`
	ResponseBody string `json:"response_body"`
}

// Method is what kiln says about one method.
type Method struct {
	Name            string
	Class           string
	HasClass        bool
	ReadOnly        bool
	HasReadOnly     bool
	ServerStreaming bool
	HTTP            []Rule
}

// Case is every method of a case, in ir-json order.
type Case struct {
	Order   []string
	Methods map[string]*Method
}

type irDoc struct {
	Files []struct {
		Services []struct {
			Methods []struct {
				Name            string `json:"name"`
				ServerStreaming bool   `json:"server_streaming"`
				HTTP            []Rule `json:"http"`
			} `json:"methods"`
		} `json:"services"`
	} `json:"files"`
}

type factsDoc struct {
	Nodes []struct {
		Kind  string `json:"kind"`
		Name  string `json:"name"`
		Facts map[string]struct {
			Value json.RawMessage `json:"value"`
		} `json:"facts"`
	} `json:"nodes"`
}

// Load reads ir.json and facts.json from dir.
func Load(dir string) (*Case, error) {
	var ir irDoc
	var facts factsDoc
	for name, v := range map[string]any{"ir.json": &ir, "facts.json": &facts} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, v); err != nil {
			return nil, err
		}
	}
	c := &Case{Methods: map[string]*Method{}}
	for _, f := range ir.Files {
		for _, s := range f.Services {
			for _, m := range s.Methods {
				c.Order = append(c.Order, m.Name)
				c.Methods[m.Name] = &Method{Name: m.Name, ServerStreaming: m.ServerStreaming, HTTP: m.HTTP}
			}
		}
	}
	for _, n := range facts.Nodes {
		m := c.Methods[n.Name]
		if n.Kind != "method" || m == nil {
			continue
		}
		if v, ok := n.Facts["aip.method_class"]; ok {
			m.HasClass = json.Unmarshal(v.Value, &m.Class) == nil
		}
		if v, ok := n.Facts["aip.read_only"]; ok {
			m.HasReadOnly = json.Unmarshal(v.Value, &m.ReadOnly) == nil
		}
	}
	return c, nil
}
