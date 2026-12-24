// Command wsprobe is a WebSocket client for the conformance script: one
// handshake, one conversation, one JSON document on stdout. It is written
// against RFC 6455 and shares no code with the runtimes it checks.
//
// Exit 0 whenever a document was printed (a refused handshake or an error
// Close is a result), 1 when no connection could be had, 2 for a wrong call.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	o, code := parseArgs(args, stderr)
	if o == nil {
		return code
	}
	deadline := time.Now().Add(o.timeout)
	c, hs, err := connect(o, deadline)
	if err != nil {
		fmt.Fprintln(stderr, "wsprobe:", errText(err))
		return 1
	}
	res := &result{}
	if hs.problem != "" {
		res.setErr(hs.problem)
	}
	if c != nil {
		converse(c, o.steps, res)
		c.nc.Close()
	}
	doc := map[string]any{"handshake": hs.json(), "frames": res.frames, "close": res.close}
	if res.frames == nil {
		doc["frames"] = []any{}
	}
	if res.err != "" {
		doc["error"] = res.err
	}
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		fmt.Fprintln(stderr, "wsprobe:", err)
		return 1
	}
	return 0
}
