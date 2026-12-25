package main

import (
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// step is one action of the conversation, run in the order given.
type step struct {
	kind string
	data []byte
	n    int
	d    time.Duration
}

type options struct {
	url         *url.URL
	headers     [][2]string
	subprotocol string
	origin      string
	version     string
	noKey       bool
	plain       bool
	steps       []step
	timeout     time.Duration
}

// stepFlag appends a step to the options when the flag is seen, so the order
// of the command line is the order of the conversation.
type stepFlag struct {
	kind string
	o    *options
	bool bool
}

func (f stepFlag) String() string   { return "" }
func (f stepFlag) IsBoolFlag() bool { return f.bool }

func (f stepFlag) Set(v string) error {
	s := step{kind: f.kind}
	var err error
	switch f.kind {
	case "send":
		s.data = []byte(v)
	case "send-binary":
		s.data, err = base64.StdEncoding.DecodeString(v)
	case "wait-statuses":
		s.n, err = strconv.Atoi(v)
	case "send-oversize":
		s.n, err = strconv.Atoi(v)
		if err == nil && (s.n < 1 || s.n > 1<<28) {
			err = errors.New("want 1 to 268435456")
		}
	case "send-fragmented":
		s.data = []byte(v)
		if len(v) < 2 {
			err = errors.New("want at least 2 bytes")
		}
	case "close":
		s.n, err = strconv.Atoi(v)
		if err == nil && (s.n < 0 || s.n > 65535) {
			err = errors.New("want 0 to 65535")
		}
	case "sleep":
		s.d, err = time.ParseDuration(v)
		if err == nil && s.d < 0 {
			err = errors.New("negative duration")
		}
	case "end", "send-invalid-utf8":
		if v == "false" {
			return nil
		}
	}
	if err != nil {
		return err
	}
	f.o.steps = append(f.o.steps, s)
	return nil
}

type headerFlag struct{ o *options }

func (headerFlag) String() string { return "" }
func (h headerFlag) Set(v string) error {
	name, val, ok := strings.Cut(v, ":")
	name = strings.TrimSpace(name)
	if !ok || name == "" {
		return errors.New("want \"Name: value\"")
	}
	h.o.headers = append(h.o.headers, [2]string{name, strings.TrimSpace(val)})
	return nil
}

// parseArgs returns the options, or an exit code (0 for help, 2 for a wrong
// call) when the run must stop; the code is -1 when the options are good.
func parseArgs(args []string, stderr io.Writer) (*options, int) {
	o := &options{}
	fs := flag.NewFlagSet("wsprobe", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: wsprobe [flags] URL   (ws:// or http://, no TLS)")
		fs.PrintDefaults()
	}
	fs.Var(headerFlag{o}, "H", "extra request header \"Name: value\" (repeatable)")
	fs.StringVar(&o.subprotocol, "subprotocol", "", "Sec-WebSocket-Protocol value to offer")
	fs.StringVar(&o.origin, "origin", "", "Origin header")
	fs.StringVar(&o.version, "version", "13", "Sec-WebSocket-Version to send")
	fs.BoolVar(&o.noKey, "no-key", false, "send no Sec-WebSocket-Key")
	fs.BoolVar(&o.plain, "plain", false, "send the GET without any upgrade header")
	fs.DurationVar(&o.timeout, "timeout", 5*time.Second, "bound for the whole run")
	for _, k := range []string{"send", "send-binary", "send-oversize", "send-fragmented", "close", "sleep", "wait-statuses"} {
		fs.Var(stepFlag{kind: k, o: o}, k, "step: "+k+" (in the order given)")
	}
	for _, k := range []string{"end", "send-invalid-utf8"} {
		fs.Var(stepFlag{kind: k, o: o, bool: true}, k, "step: "+k+" (in the order given)")
	}
	var pos []string
	rest := args
	for {
		if err := fs.Parse(rest); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil, 0
			}
			return nil, 2
		}
		if fs.NArg() == 0 {
			break
		}
		pos = append(pos, fs.Arg(0))
		rest = fs.Args()[1:]
	}
	if len(pos) != 1 {
		fmt.Fprintln(stderr, "wsprobe: want exactly one URL")
		return nil, 2
	}
	u, err := url.Parse(pos[0])
	if err != nil || u.Host == "" || (u.Scheme != "ws" && u.Scheme != "http") {
		fmt.Fprintln(stderr, "wsprobe: URL must be ws:// or http:// with a host (no TLS)")
		return nil, 2
	}
	if o.timeout <= 0 {
		fmt.Fprintln(stderr, "wsprobe: -timeout must be positive")
		return nil, 2
	}
	o.url = u
	return o, -1
}
