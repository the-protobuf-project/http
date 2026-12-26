package main

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func echoServer(t *testing.T, got chan<- []frame) string {
	return startServer(t, func(c *conn) {
		c.accept("transcode.v1.json")
		var in []frame
		for {
			f := c.recv(t)
			in = append(in, f)
			if f.op == opClose || string(f.payload) == `{"end":{}}` {
				break
			}
		}
		got <- in
		c.send(true, opText, []byte(`{"message":{"n":1}}`))
		c.send(true, opBin, []byte{1, 2, 3})
		c.send(true, opText, []byte("plain words"))
		c.sendClose(4005, "gone")
		c.recv(t)
	})
}

func TestMessagesAndClose(t *testing.T) {
	got := make(chan []frame, 2)
	url := echoServer(t, got)
	args := []string{"-send", `{"message":{"a":1}}`, "-send-binary", "AQID", "-end"}
	code, out := probe(t, url, args...)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	in := <-got
	if len(in) != 3 || string(in[0].payload) != `{"message":{"a":1}}` || in[0].op != opText ||
		in[1].op != opBin || !bytes.Equal(in[1].payload, []byte{1, 2, 3}) {
		t.Errorf("server saw %+v", in)
	}
	want := `  "close": {
    "code": 4005,
    "reason": "gone"
  },
  "frames": [
    {
      "json": {
        "message": {
          "n": 1
        }
      },
      "type": "text"
    },
    {
      "base64": "AQID",
      "type": "binary"
    },
    {
      "text": "plain words",
      "type": "text"
    }
  ],`
	if !strings.Contains(out, want) {
		t.Errorf("document:\n%s", out)
	}
	_, out2 := probe(t, url, args...)
	<-got
	mustEqual(t, "second run", out2, out)
}

func TestProbeRepliesToClose(t *testing.T) {
	reply := make(chan frame, 1)
	url := startServer(t, func(c *conn) {
		c.accept("")
		c.sendClose(4005, "why")
		reply <- c.recv(t)
	})
	probe(t, url)
	f := <-reply
	if f.op != opClose || !bytes.Equal(f.payload, []byte{0x0f, 0xa5}) {
		t.Errorf("reply %+v", f)
	}
}

func TestDroppedWithoutClose(t *testing.T) {
	url := startServer(t, func(c *conn) {
		c.accept("")
		c.send(true, opText, []byte("1"))
	})
	_, out := probe(t, url)
	d := decode(t, out)
	if v, ok := d["close"]; !ok || v != nil {
		t.Errorf("close = %v", v)
	}
	if _, has := d["error"]; has {
		t.Errorf("error: %v", d["error"])
	}
	if f := d["frames"].([]any); len(f) != 1 || f[0].(map[string]any)["json"] != 1.0 {
		t.Errorf("frames: %v", f)
	}
}

func TestPingAnswered(t *testing.T) {
	reply := make(chan frame, 1)
	url := startServer(t, func(c *conn) {
		c.accept("")
		c.send(true, opPing, []byte("p1"))
		reply <- c.recv(t)
		c.sendClose(1000, "")
		c.recv(t)
	})
	_, out := probe(t, url)
	f := <-reply
	if f.op != opPong || string(f.payload) != "p1" {
		t.Errorf("reply %+v", f)
	}
	if decode(t, out)["close"].(map[string]any)["code"] != 1000.0 {
		t.Errorf("document: %s", out)
	}
}

func TestFragments(t *testing.T) {
	got := make(chan []frame, 1)
	url := startServer(t, func(c *conn) {
		c.accept("")
		c.send(false, opText, []byte(`{"a":`))
		c.send(true, opPing, nil) // a control frame between fragments
		c.send(false, opCont, []byte("[1,"))
		c.send(true, opCont, []byte("2]}"))
		c.send(false, opBin, []byte{9})
		c.send(true, opCont, []byte{8})
		// The pong may come before, between or after the two fragments.
		var in, pongs []frame
		for len(in)+len(pongs) < 3 {
			if f := c.recv(t); f.op == opPong {
				pongs = append(pongs, f)
			} else {
				in = append(in, f)
			}
		}
		got <- in
		c.sendClose(1000, "")
		c.recv(t)
	})
	_, out := probe(t, url, "-send-fragmented", "abcde")
	in := <-got
	if len(in) != 2 || in[0].fin || in[0].op != opText || !in[1].fin || in[1].op != opCont ||
		string(in[0].payload)+string(in[1].payload) != "abcde" {
		t.Errorf("fragments %+v", in)
	}
	d := decode(t, out)
	f := d["frames"].([]any)
	if len(f) != 2 || f[0].(map[string]any)["json"].(map[string]any)["a"] == nil ||
		f[1].(map[string]any)["base64"] != "CQg=" {
		t.Errorf("frames: %v", f)
	}
}

func TestOddSendsAndClose(t *testing.T) {
	got := make(chan []frame, 1)
	url := startServer(t, func(c *conn) {
		c.accept("")
		var in []frame
		for len(in) < 3 {
			in = append(in, c.recv(t))
		}
		got <- in
		c.sendClose(1009, "too big")
		io.Copy(io.Discard, c.br)
	})
	_, out := probe(t, url, "-send-invalid-utf8", "-send-oversize", "70000", "-close", "1001")
	in := <-got
	if len(in) != 3 || in[0].op != opText || len(in[1].payload) != 70000 ||
		in[2].op != opClose || !bytes.Equal(in[2].payload, []byte{0x03, 0xe9}) {
		t.Errorf("server saw %d frames", len(in))
	}
	if decode(t, out)["close"].(map[string]any)["code"] != 1009.0 {
		t.Errorf("document: %s", out)
	}
}

func TestTimeout(t *testing.T) {
	url := startServer(t, func(c *conn) {
		c.accept("")
		c.send(true, opText, []byte("1"))
		io.Copy(io.Discard, c.br) // hold the connection open
	})
	code, out := probe(t, url, "-timeout", "300ms")
	d := decode(t, out)
	if code != 0 || d["error"] != "timeout" || len(d["frames"].([]any)) != 1 {
		t.Errorf("exit %d: %s", code, out)
	}
}
