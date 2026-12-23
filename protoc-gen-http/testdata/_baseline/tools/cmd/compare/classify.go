package main

import (
	"fmt"
	"sort"
	"strings"
)

// pascal turns a kiln class such as "batch_get" into the Pattern spelling
// "BatchGet".
func pascal(class string) string {
	var b strings.Builder
	for _, p := range strings.Split(class, "_") {
		if p != "" {
			b.WriteString(strings.ToUpper(p[:1]) + p[1:])
		}
	}
	return b.String()
}

// classify writes one line per method: the old pattern, mutating and server
// stream beside kiln's class, read_only and server_streaming. A method only one
// side knows is marked DIFF too. The totals follow.
func classify(cases []caseData) string {
	var b strings.Builder
	b.WriteString("# classify: old = protokit v1.4.3 service.Build, kiln = kiln 0.4.2 facts and ir-json\n")
	b.WriteString("# DIFF(class): kiln class does not map to the old Pattern (get to Get, batch_get to BatchGet, custom to Custom)\n")
	b.WriteString("# DIFF(mutating): old Mutating is not the negation of kiln read_only\n")
	b.WriteString("# DIFF(stream): old ServerStream differs from kiln server_streaming\n")
	b.WriteString("# DIFF(missing): the method is in one side only\n\n")
	byPair := map[string]int{}
	byDiff := map[string]int{}
	total, diffs, onlyOld, onlyKiln := 0, 0, 0, 0
	seen := map[string]bool{}
	for _, c := range cases {
		for _, m := range c.Old.Methods {
			total++
			seen[c.Name+" "+m.FullName] = true
			k := c.Kiln.Methods[m.FullName]
			if k == nil {
				onlyOld++
				diffs++
				byDiff["missing"]++
				fmt.Fprintf(&b, "%s %s pattern=%s class=- mutating=%t read_only=- old_server_stream=%t kiln_server_streaming=- DIFF(missing)\n",
					c.Name, m.FullName, m.Pattern, m.Mutating, m.ServerStream)
				continue
			}
			var d []string
			if !k.HasClass || pascal(k.Class) != m.Pattern {
				d = append(d, "class")
			}
			if !k.HasReadOnly || m.Mutating == k.ReadOnly {
				d = append(d, "mutating")
			}
			if m.ServerStream != k.ServerStreaming {
				d = append(d, "stream")
			}
			byPair[m.Pattern+" -> "+k.Class]++
			fmt.Fprintf(&b, "%s %s pattern=%s class=%s mutating=%t read_only=%t old_server_stream=%t kiln_server_streaming=%t",
				c.Name, m.FullName, m.Pattern, k.Class, m.Mutating, k.ReadOnly, m.ServerStream, k.ServerStreaming)
			if len(d) > 0 {
				diffs++
				for _, r := range d {
					byDiff[r]++
				}
				fmt.Fprintf(&b, " DIFF(%s)", strings.Join(d, ","))
			}
			b.WriteString("\n")
		}
		for _, name := range c.Kiln.Order {
			if !seen[c.Name+" "+name] {
				onlyKiln++
				diffs++
				byDiff["missing"]++
				k := c.Kiln.Methods[name]
				fmt.Fprintf(&b, "%s %s pattern=- class=%s mutating=- read_only=%t old_server_stream=- kiln_server_streaming=%t DIFF(missing)\n",
					c.Name, name, k.Class, k.ReadOnly, k.ServerStreaming)
			}
		}
	}
	fmt.Fprintf(&b, "\n# totals\n# cases: %d\n# methods in old: %d\n# methods only in old: %d\n# methods only in kiln: %d\n",
		len(cases), total, onlyOld, onlyKiln)
	fmt.Fprintf(&b, "# methods with a DIFF: %d\n", diffs)
	for _, r := range []string{"class", "mutating", "stream", "missing"} {
		fmt.Fprintf(&b, "# DIFF(%s): %d\n", r, byDiff[r])
	}
	var pairs []string
	for p := range byPair {
		pairs = append(pairs, p)
	}
	sort.Strings(pairs)
	b.WriteString("# old Pattern -> kiln class (methods in both):\n")
	for _, p := range pairs {
		fmt.Fprintf(&b, "#   %s: %d\n", p, byPair[p])
	}
	return b.String()
}
