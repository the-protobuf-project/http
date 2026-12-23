package main

// adversarial is every input added to the strings the old targets pass, to
// stress the two naming implementations. Grouped by what each group probes.
var adversarial = concat(
	// digits
	[]string{"0", "1", "5", "10", "v1", "v2", "2fa", "a1b2", "user2", "user2Name", "foo_2bar", "foo2Bar", "x_1", "1_x", "9S"},
	// acronyms, in every case style
	[]string{"HTTPServer", "http_server", "httpServer", "userID", "user_id", "user_ID", "userId", "ID", "id", "Id", "ids", "IDs",
		"URL", "url", "Url", "XMLHTTPRequest", "getHTTPResponseCode", "ABC", "ABc", "aBC", "a_B", "api", "API", "Api", "uid",
		"sql", "db", "json", "xml", "html", "ok", "OK", "ip", "isbn", "uuid", "https", "uri", "id_card", "user_url_id"},
	// underscores
	[]string{"_", "__", "___", "a__b", "_a", "a_", "__x__", "a_b_c", "_id", "id_", "_id_", "foo__bar_"},
	// leading digits and punctuation
	[]string{"1abc", "0_x", "-", "a-b", "a.b", "name.first", "name_first", "a b", " ", "a/b", "a:b", "*", "**"},
	// case styles
	[]string{"focusTime", "FOCUS_TIME", "Focus_Time", "fooBarBaz", "FooBar", "fooBar", "foo_bar", "FOO", "foo", "Foo", "fOO", "aB", "Ab"},
	// non-ASCII
	[]string{"héllo", "éa", "ñ_a", "日本語", "ǆa", "ß", "İd"},
	// the empty string
	[]string{""},
	// the words the match and span words add
	[]string{"any", "rest", "root", "end", "to"},
	// Go keywords and predeclared names
	[]string{"break", "case", "chan", "const", "continue", "default", "defer", "else", "fallthrough", "for", "func", "go", "goto",
		"if", "import", "interface", "map", "package", "range", "return", "select", "struct", "switch", "type", "var",
		"string", "int", "nil", "error", "init", "main"},
	// Rust keywords, strict and reserved
	[]string{"as", "async", "await", "dyn", "crate", "self", "Self", "super", "mod", "impl", "loop", "match", "move", "mut",
		"pub", "ref", "trait", "unsafe", "use", "where", "while", "abstract", "become", "box", "do", "final", "macro",
		"override", "priv", "typeof", "unsized", "virtual", "yield", "try", "gen", "fn", "let", "enum", "extern", "static",
		"true", "false", "in"},
)

func concat(groups ...[]string) []string {
	var out []string
	for _, g := range groups {
		out = append(out, g...)
	}
	return out
}
