// Package words holds MatchWords, CaptureWords and SpanWords exactly as the old
// plugin has them in plugin/target/table/ident.go (origin/main a5afefe). The
// targets build their identifiers from these words, and the words are the
// strings the old plugin passes to naming.PascalGo and naming.ScreamingSnake, so
// the tool needs the same ones. They are copied because that file sits in the
// old plugin's module; see PROOFS for how the copy is checked.
package words

import (
	"fmt"
	"strings"

	"github.com/the-protobuf-project/protokit/service/httprule"
)

// MatchWords returns the words a match sequence is named after: its path shape,
// with the wildcards spelled out.
//
// Spelling them matters. `/v1/artists` and `/v1/artists/*` pin the same
// literal, so naming by literals alone would collide and leave a reader with
// two identifiers distinguished by a numeric suffix, neither of which says
// which is which. Spelling the shape gives "artists" and "artists any".
//
// The version segment is dropped because every route in a v1 API pins "v1", so
// it distinguishes nothing.
func MatchWords(route *httprule.Route) []string {
	var words []string
	for _, segment := range route.Segments {
		switch segment.Kind {
		case httprule.KindLiteral:
			if !isVersion(segment.Literal) {
				words = append(words, segment.Literal)
			}
		case httprule.KindSingle:
			words = append(words, "any")
		case httprule.KindMulti:
			words = append(words, "rest")
		}
	}
	if len(words) == 0 {
		words = append(words, "root")
	}
	return words
}

// CaptureWords returns the words a capture set is named after: the fields it
// binds, with the path separators flattened.
func CaptureWords(route *httprule.Route) []string {
	words := make([]string, len(route.Captures))
	for i, capture := range route.Captures {
		words[i] = strings.ReplaceAll(capture.Name(), ".", "_")
	}
	return words
}

// SpanWords returns the first capture's span as words, for a target that puts
// the span in the identifier.
//
// A span disambiguates what the field name alone cannot: two routes both
// binding "name" from different positions are different sets, and a name that
// omitted the span would collide and be resolved by a numeric suffix that says
// nothing.
func SpanWords(route *httprule.Route) []string {
	if len(route.Captures) == 0 {
		return nil
	}
	span := route.Captures[0]
	end := "end"
	if span.End != httprule.ToEnd {
		end = fmt.Sprintf("%d", span.End)
	}
	return []string{fmt.Sprintf("%d", span.Start), end}
}

// isVersion reports whether a literal is a version segment, which carries no
// information in an identifier: every route in a v1 API pins "v1".
func isVersion(literal string) bool {
	if len(literal) < 2 || literal[0] != 'v' {
		return false
	}
	for _, c := range literal[1:] {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
