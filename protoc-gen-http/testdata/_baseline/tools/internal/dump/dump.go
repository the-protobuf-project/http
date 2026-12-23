// Package dump is the file protoc-gen-olddump writes and cmd/compare reads: what
// the old plugin's protokit v1.4.3 service IR says about every method, and every
// string the old targets hand to protokit's naming functions.
package dump

// Old is the whole of one case's old-side dump (old.json).
type Old struct {
	Methods []Method `json:"methods"`
	Calls   []Call   `json:"calls"`
}

// Method is one RPC of the service IR, bound or not.
type Method struct {
	Service      string    `json:"service"`
	Name         string    `json:"method"`
	FullName     string    `json:"full_name"`
	Pattern      string    `json:"pattern"` // Pattern.String()
	Mutating     bool      `json:"mutating"`
	ServerStream bool      `json:"server_stream"`
	Bindings     []Binding `json:"bindings"`
}

// Binding is one http rule, in the order the IR holds them.
type Binding struct {
	Index      int    `json:"index"`
	HTTPMethod string `json:"http_method"`
	Raw        string `json:"template_raw"` // Template.Raw, verb included
	Verb       string `json:"verb"`         // Template.Verb, no colon
	// Body is "*" for a wildcard, the field's JSON name for a named body, or ""
	// for no body. BodyProto is the same field in proto spelling.
	Body      string `json:"body"`
	BodyProto string `json:"body_proto"`
	// ResponseBody and ResponseBodyProto are the same for response_body.
	ResponseBody      string `json:"response_body"`
	ResponseBodyProto string `json:"response_body_proto"`
	Source            string `json:"source"` // Route.Source
}

// Call is one string an old target passes to a protokit naming function.
type Call struct {
	Func   string `json:"func"`   // "PascalGo" or "ScreamingSnake"
	Origin string `json:"origin"` // e.g. "go:method", "rust:match"
	Input  string `json:"input"`
	Output string `json:"output"`
	Where  string `json:"where"` // "full.Method.Name#binding index"
}
