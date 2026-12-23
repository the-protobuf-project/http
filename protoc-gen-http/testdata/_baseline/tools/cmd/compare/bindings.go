package main

import (
	"fmt"
	"sort"
	"strings"

	"example.invalid/baseline-tools/internal/dump"
	"example.invalid/baseline-tools/internal/kiln"
)

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// diffBindings names what differs between the two lists: the count, the order
// (the same rules in another order), or the verb, path, body or response_body
// of a rule at an index, with the index.
func diffBindings(old []dump.Binding, k []kiln.Rule) (reasons []string, bodyNote string) {
	if len(old) != len(k) {
		reasons = append(reasons, fmt.Sprintf("count(old=%d,kiln=%d)", len(old), len(k)))
	}
	n := min(len(old), len(k))
	var field []string
	for i := 0; i < n; i++ {
		o, r := old[i], k[i]
		if o.HTTPMethod != r.Verb {
			field = append(field, fmt.Sprintf("verb[%d]", i))
		}
		if o.Raw != r.Path {
			field = append(field, fmt.Sprintf("path[%d]", i))
		}
		if o.Body != r.Body {
			field = append(field, fmt.Sprintf("body[%d]", i))
			if o.BodyProto == r.Body {
				bodyNote = "body differs in spelling only: kiln has the proto field name, old prints the JSON name"
			}
		}
		if o.ResponseBody != r.ResponseBody {
			field = append(field, fmt.Sprintf("response_body[%d]", i))
		}
	}
	if len(field) > 0 && len(old) == len(k) && sameSet(old, k) {
		reasons = append(reasons, "order")
	} else {
		reasons = append(reasons, field...)
	}
	return reasons, bodyNote
}

func key(verb, path, body, resp string) string {
	return verb + " " + path + " body=" + body + " resp=" + resp
}

// sameSet reports whether both lists hold the same rules in any order.
func sameSet(old []dump.Binding, k []kiln.Rule) bool {
	var a, b []string
	for _, o := range old {
		a = append(a, key(o.HTTPMethod, o.Raw, o.Body, o.ResponseBody))
	}
	for _, r := range k {
		b = append(b, key(r.Verb, r.Path, r.Body, r.ResponseBody))
	}
	sort.Strings(a)
	sort.Strings(b)
	return strings.Join(a, "\n") == strings.Join(b, "\n")
}

func oldRule(o dump.Binding) string {
	s := o.HTTPMethod + " " + o.Raw
	if o.Verb != "" {
		s += " verb=" + o.Verb
	}
	return s + tail(o.Body, o.ResponseBody)
}

func kilnRule(r kiln.Rule) string { return r.Verb + " " + r.Path + tail(r.Body, r.ResponseBody) }

func tail(body, resp string) string {
	s := ""
	if body != "" {
		s += " body=" + body
	}
	if resp != "" {
		s += " response_body=" + resp
	}
	return s
}

// bindings writes, per method, one line with both lists of http rules in order,
// and DIFF when they differ. An old rule shows the HTTP method, Template.Raw (the
// verb suffix included), verb= when Template.Verb is set, and body and
// response_body when set; body is "*" or the field's JSON name. A kiln rule shows
// the same from ir-json. kiln's path is compared with Template.Raw.
func bindings(cases []caseData) string {
	var b strings.Builder
	b.WriteString("# bindings: per method, old = protokit v1.4.3 Binding list, kiln = kiln 0.4.2 ir-json http rules, both in order\n")
	b.WriteString("# a rule is: HTTP-METHOD PATH [verb=V] [body=B] [response_body=R]; rules are separated by ' ; '\n")
	b.WriteString("# DIFF when count, order, verb, path or body differ (response_body is compared too)\n\n")
	methods, withRules, diffs, srcBad := 0, 0, 0, 0
	kinds := map[string]int{}
	for _, c := range cases {
		for _, m := range c.Old.Methods {
			var rules []kiln.Rule
			if k := c.Kiln.Methods[m.FullName]; k != nil {
				rules = k.HTTP
			}
			methods++
			if len(m.Bindings) > 0 {
				withRules++
			}
			var olds, kilns []string
			for i, o := range m.Bindings {
				olds = append(olds, oldRule(o))
				if o.Source != fmt.Sprintf("%s binding %d", m.FullName, i) {
					srcBad++
				}
			}
			for _, r := range rules {
				kilns = append(kilns, kilnRule(r))
			}
			fmt.Fprintf(&b, "%s %s old=[%s] kiln=[%s]", c.Name, m.FullName, strings.Join(olds, " ; "), strings.Join(kilns, " ; "))
			reasons, note := diffBindings(m.Bindings, rules)
			if len(reasons) > 0 {
				diffs++
				fmt.Fprintf(&b, " DIFF(%s)", strings.Join(reasons, ","))
				for _, r := range reasons {
					kinds[r[:strings.IndexAny(r+"[(", "[(")]]++
				}
			}
			if note != "" {
				fmt.Fprintf(&b, " (%s)", note)
			}
			b.WriteString("\n")
		}
	}
	fmt.Fprintf(&b, "\n# totals\n# cases: %d\n# methods: %d\n# methods with old bindings: %d\n# methods with a DIFF: %d\n", len(cases), methods, withRules, diffs)
	for _, r := range []string{"count", "order", "verb", "path", "body", "response_body"} {
		fmt.Fprintf(&b, "# DIFF(%s): %d\n", r, kinds[r])
	}
	fmt.Fprintf(&b, "# old Route.Source other than \"FULLNAME binding INDEX\": %d\n", srcBad)
	return b.String()
}
