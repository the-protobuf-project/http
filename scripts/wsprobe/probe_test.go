package main

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

func decode(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, s)
	}
	return m
}

func TestRefusedHandshake(t *testing.T) {
	url := startServer(t, func(c *conn) {
		body := `{"error":{"code":401,"status":"UNAUTHENTICATED"}}`
		c.nc.Write([]byte("HTTP/1.1 401 Unauthorized\r\nContent-Type: application/json\r\n" +
			"WWW-Authenticate: Bearer\r\nX-Other: no\r\nContent-Length: " + strconv.Itoa(len(body)) + "\r\nConnection: close\r\n\r\n" + body))
	})
	code, out := probe(t, url)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := `{
  "close": null,
  "frames": [],
  "handshake": {
    "body": {
      "error": {
        "code": 401,
        "status": "UNAUTHENTICATED"
      }
    },
    "headers": {
      "content-type": "application/json",
      "www-authenticate": "Bearer"
    },
    "status": 401
  }
}
`
	mustEqual(t, "document", out, want)
}

func TestRefusedWithTextBody(t *testing.T) {
	url := startServer(t, func(c *conn) {
		c.nc.Write([]byte("HTTP/1.1 426 Upgrade Required\r\nUpgrade: websocket\r\nSec-WebSocket-Version: 13\r\n" +
			"Content-Length: 4\r\nConnection: close\r\n\r\nnope"))
	})
	_, out := probe(t, url, "-version", "8")
	d := decode(t, out)
	hs := d["handshake"].(map[string]any)
	if hs["status"] != 426.0 || hs["body"] != "nope" {
		t.Errorf("handshake: %v", hs)
	}
	h := hs["headers"].(map[string]any)
	if h["upgrade"] != "websocket" || h["sec-websocket-version"] != "13" {
		t.Errorf("headers: %v", h)
	}
}

func TestSubprotocolAndRequest(t *testing.T) {
	seen := make(chan map[string]string, 1)
	url := startServer(t, func(c *conn) {
		h := map[string]string{"proto": c.req.Header.Get("Sec-WebSocket-Protocol"),
			"origin": c.req.Header.Get("Origin"), "x": c.req.Header.Get("X-Test"),
			"version": c.req.Header.Get("Sec-WebSocket-Version"), "path": c.req.URL.RequestURI(),
			"auth": c.req.Header.Get("Authorization")}
		seen <- h
		c.accept("transcode.v1.json")
		c.sendClose(1000, "")
		c.recv(t)
	})
	code, out := probe(t, url, "-subprotocol", "nope, transcode.v1.json", "-origin", "https://a.example",
		"-H", "X-Test: 7", "-H", "Authorization: Bearer t")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	s := <-seen
	want := map[string]string{"proto": "nope, transcode.v1.json", "origin": "https://a.example", "x": "7",
		"version": "13", "path": "/v1/path?x=1", "auth": "Bearer t"}
	for k, v := range want {
		if s[k] != v {
			t.Errorf("request %s = %q, want %q", k, s[k], v)
		}
	}
	d := decode(t, out)
	hs := d["handshake"].(map[string]any)
	if _, has := hs["body"]; has || hs["status"] != 101.0 {
		t.Errorf("handshake: %v", hs)
	}
	if hs["headers"].(map[string]any)["sec-websocket-protocol"] != "transcode.v1.json" {
		t.Errorf("headers: %v", hs["headers"])
	}
	if c := d["close"].(map[string]any); c["code"] != 1000.0 {
		t.Errorf("close: %v", c)
	}
}

func TestPlainAndNoKey(t *testing.T) {
	seen := make(chan string, 2)
	url := startServer(t, func(c *conn) {
		seen <- c.req.Header.Get("Upgrade") + "|" + c.req.Header.Get("Sec-WebSocket-Key") + "|" +
			c.req.Header.Get("Sec-WebSocket-Version")
		c.nc.Write([]byte("HTTP/1.1 400 Bad Request\r\nContent-Length: 2\r\nConnection: close\r\n\r\n{}"))
	})
	probe(t, url, "-plain")
	probe(t, url, "-no-key")
	if got := <-seen; got != "||" {
		t.Errorf("plain sent %q", got)
	}
	if got := <-seen; !strings.HasPrefix(got, "websocket||13") {
		t.Errorf("no-key sent %q", got)
	}
}

func TestExitCodes(t *testing.T) {
	if code, _ := probe(t, "ftp://x/"); code != 2 {
		t.Errorf("bad scheme: exit %d", code)
	}
	if code, _ := probe(t, "ws://127.0.0.1:1/", "-close", "70000"); code != 2 {
		t.Errorf("bad close code: exit %d", code)
	}
	if code, _ := probe(t, "ws://127.0.0.1:1/", "-bogus"); code != 2 {
		t.Errorf("unknown flag: exit %d", code)
	}
	if code, _ := probe(t, "ws://127.0.0.1:1/"); code != 1 {
		t.Errorf("refused connection: exit %d", code)
	}
}
