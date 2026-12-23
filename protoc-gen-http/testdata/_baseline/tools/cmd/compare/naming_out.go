package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

func j(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// packed joins items, per to a line, as the body of a JSON array or object.
func packed(items []string, per int, indent string) string {
	var b strings.Builder
	for i := 0; i < len(items); i += per {
		end := min(i+per, len(items))
		b.WriteString(indent + strings.Join(items[i:end], ", "))
		if end < len(items) {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	return b.String()
}

// namingJSON renders naming.json. It is valid JSON, written by hand so that a
// few hundred inputs take a few dozen lines: entries and mismatches are packed
// several to a line, and "columns" says what each array holds.
func namingJSON(cases []caseData) (string, error) {
	res, err := computeNaming(cases)
	if err != nil {
		return "", err
	}
	isAdv := map[string]bool{}
	var adv []string
	for _, s := range adversarial {
		if !isAdv[s] {
			isAdv[s] = true
			adv = append(adv, s)
		}
	}
	sort.Strings(adv)

	var b strings.Builder
	b.WriteString("{\n")
	fmt.Fprintf(&b, "  \"protokit\": %s,\n", j("github.com/the-protobuf-project/protokit v1.4.3: naming.PascalGo, naming.ScreamingSnake"))
	fmt.Fprintf(&b, "  \"abi\": %s,\n", j("github.com/the-protobuf-project/kiln/abi/go v0.4.2: naming.GoName, gonames.CamelCase, naming.UpperSnake"))
	fmt.Fprintf(&b, "  \"columns\": {\"entries\": %s, \"mismatches\": %s},\n",
		j([]string{"PascalGo", "ScreamingSnake", "GoName", "CamelCase", "UpperSnake"}), j([]string{"input", "protokit", "abi"}))
	fmt.Fprintf(&b, "  \"counts\": {\"passed_by_old\": %d, \"adversarial\": %d, \"inputs\": %d},\n", res.PassedCount, len(adv), len(res.Rows))

	var equalAll, counts, mism []string
	for _, p := range pairNames {
		var ms []string
		for _, r := range res.Rows {
			if !r.equal(p) {
				ms = append(ms, j([]string{r.Input, r.protokitSide(p), r.abiSide(p)}))
			}
		}
		equalAll = append(equalAll, fmt.Sprintf("%s: %t", j(p), len(ms) == 0))
		counts = append(counts, fmt.Sprintf("%s: %d", j(p), len(ms)))
		body := "[]"
		if len(ms) > 0 {
			body = "[\n" + packed(ms, 3, "      ") + "    ]"
		}
		mism = append(mism, "    "+j(p)+": "+body)
	}
	fmt.Fprintf(&b, "  \"equal_on_all_inputs\": {%s},\n", strings.Join(equalAll, ", "))
	fmt.Fprintf(&b, "  \"mismatch_counts\": {%s},\n", strings.Join(counts, ", "))
	b.WriteString("  \"mismatches\": {\n" + strings.Join(mism, ",\n") + "\n  },\n")

	origins := make([]string, 0, len(res.ByOrigin))
	for o := range res.ByOrigin {
		origins = append(origins, o)
	}
	sort.Strings(origins)
	var passed []string
	for _, o := range origins {
		passed = append(passed, "    "+j(o)+": "+j(res.ByOrigin[o]))
	}
	b.WriteString("  \"passed_by_old\": {\n" + strings.Join(passed, ",\n") + "\n  },\n")
	fmt.Fprintf(&b, "  \"adversarial\": %s,\n", j(adv))

	rows := make([]string, len(res.Rows))
	for i, r := range res.Rows {
		rows[i] = j(r.Input) + ": " + j(r.Out)
	}
	b.WriteString("  \"entries\": {\n" + packed(rows, 3, "    ") + "  }\n}\n")
	return b.String(), nil
}
