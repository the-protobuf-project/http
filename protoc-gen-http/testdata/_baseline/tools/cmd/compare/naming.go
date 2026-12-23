package main

import (
	"fmt"
	"sort"

	"github.com/the-protobuf-project/kiln/abi/go/gonames"
	abinaming "github.com/the-protobuf-project/kiln/abi/go/naming"
	"github.com/the-protobuf-project/protokit/naming"
)

// The three comparisons: which abi/go v0.4.2 function stands against which
// protokit v1.4.3 function.
const (
	pGoName = "PascalGo == GoName"
	pCamel  = "PascalGo == CamelCase"
	pUpper  = "ScreamingSnake == UpperSnake"
)

var pairNames = []string{pGoName, pCamel, pUpper}

// row is the five results for one input, in the order of columns.
type row struct {
	Input string
	Out   [5]string // PascalGo, ScreamingSnake, GoName, CamelCase, UpperSnake
}

func (r row) equal(pair string) bool {
	switch pair {
	case pGoName:
		return r.Out[0] == r.Out[2]
	case pCamel:
		return r.Out[0] == r.Out[3]
	}
	return r.Out[1] == r.Out[4]
}

// abiSide is the result of the abi function the pair compares with.
func (r row) abiSide(pair string) string {
	switch pair {
	case pGoName:
		return r.Out[2]
	case pCamel:
		return r.Out[3]
	}
	return r.Out[4]
}

func (r row) protokitSide(pair string) string {
	if pair == pUpper {
		return r.Out[1]
	}
	return r.Out[0]
}

// naming is everything naming.json says.
type namingResult struct {
	Rows        []row
	ByOrigin    map[string][]string // origin -> sorted distinct inputs
	PassedCount int
}

// computeNaming runs protokit's PascalGo and ScreamingSnake and abi/go's
// GoName, CamelCase and UpperSnake on every string the old targets passed (the
// calls of every case's old.json) and on the adversarial inputs. A recorded
// output that protokit does not give again is an error.
func computeNaming(cases []caseData) (*namingResult, error) {
	res := &namingResult{ByOrigin: map[string][]string{}}
	seenOrigin := map[string]map[string]bool{}
	all := map[string]bool{}
	for _, c := range cases {
		for _, call := range c.Old.Calls {
			var got string
			if call.Func == "PascalGo" {
				got = naming.PascalGo(call.Input)
			} else {
				got = naming.ScreamingSnake(call.Input)
			}
			if got != call.Output {
				return nil, fmt.Errorf("%s: old.json says %s(%q)=%q, protokit now gives %q", c.Name, call.Func, call.Input, call.Output, got)
			}
			if seenOrigin[call.Origin] == nil {
				seenOrigin[call.Origin] = map[string]bool{}
			}
			seenOrigin[call.Origin][call.Input] = true
			all[call.Input] = true
		}
	}
	res.PassedCount = len(all)
	for origin, set := range seenOrigin {
		for s := range set {
			res.ByOrigin[origin] = append(res.ByOrigin[origin], s)
		}
		sort.Strings(res.ByOrigin[origin])
	}
	for _, s := range adversarial {
		all[s] = true
	}
	for s := range all {
		res.Rows = append(res.Rows, row{Input: s, Out: [5]string{
			naming.PascalGo(s), naming.ScreamingSnake(s),
			abinaming.GoName(s), gonames.CamelCase(s), abinaming.UpperSnake(s),
		}})
	}
	sort.Slice(res.Rows, func(i, j int) bool { return res.Rows[i].Input < res.Rows[j].Input })
	return res, nil
}
