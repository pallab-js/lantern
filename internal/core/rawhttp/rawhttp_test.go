package rawhttp

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// rawServer serves a single fixed raw response then closes.
func rawServer(t *testing.T, resp string) (host, port string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		// Drain the request so closing does not send a TCP RST that races the
		// client's read of the response.
		_ = c.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		buf := make([]byte, 4096)
		_, _ = c.Read(buf)
		_, _ = c.Write([]byte(resp))
	}()
	t.Cleanup(func() { ln.Close() })
	h, p, _ := net.SplitHostPort(ln.Addr().String())
	return h, p
}

func TestSendContentLength(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "5")
		_, _ = w.Write([]byte("hello"))
	}))
	defer origin.Close()
	host, port := split(t, origin.URL)

	res, err := Send(context.Background(), Target{Host: host, Port: port}, []byte("GET / HTTP/1.1\r\nHost: x\r\n\r\n"), Options{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(res.RespRaw), "hello") {
		t.Fatalf("resp = %q", res.RespRaw)
	}
}

func TestSendChunked(t *testing.T) {
	host, port := rawServer(t, "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n5\r\nhello\r\n0\r\n\r\n")
	res, err := Send(context.Background(), Target{Host: host, Port: port}, []byte("GET / HTTP/1.1\r\nHost: x\r\n\r\n"), Options{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(res.RespRaw), "hello") {
		t.Fatalf("resp = %q", res.RespRaw)
	}
}

func TestSendCloseDelimited(t *testing.T) {
	host, port := rawServer(t, "HTTP/1.1 200 OK\r\n\r\nclose-delimited-body")
	res, err := Send(context.Background(), Target{Host: host, Port: port}, []byte("GET / HTTP/1.1\r\nHost: x\r\n\r\n"), Options{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(res.RespRaw), "close-delimited-body") {
		t.Fatalf("resp = %q", res.RespRaw)
	}
}

func TestSendHeadNoBody(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(200)
	}))
	defer origin.Close()
	host, port := split(t, origin.URL)
	res, err := Send(context.Background(), Target{Host: host, Port: port}, []byte("HEAD / HTTP/1.1\r\nHost: x\r\n\r\n"), Options{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	// HEAD responses have headers but no body; Send must not block waiting for 100 bytes.
	if strings.Contains(string(res.RespRaw), "100") == false {
		t.Fatalf("expected headers in %q", res.RespRaw)
	}
}

func TestEnsureContentLength(t *testing.T) {
	in := []byte("POST / HTTP/1.1\r\nHost: x\r\n\r\nbody")
	out := ensureContentLength(in)
	if !strings.Contains(string(out), "Content-Length: 4") {
		t.Fatalf("out = %q", out)
	}
	// Already has Content-Length: unchanged.
	in2 := []byte("POST / HTTP/1.1\r\nContent-Length: 4\r\n\r\nbody")
	if string(ensureContentLength(in2)) != string(in2) {
		t.Fatal("should not modify when Content-Length present")
	}
}

func FuzzReadResponse(f *testing.F) {
	seeds := []string{
		"HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nhi",
		"HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n0\r\n\r\n",
		"garbage",
		"HTTP/1.1 500 \r\n\r\n",
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		br := bufio.NewReader(strings.NewReader(string(b)))
		_, _ = readResponse(br, "GET") // must never panic
	})
}

func split(t *testing.T, rawURL string) (host, port string) {
	t.Helper()
	s := strings.TrimPrefix(rawURL, "http://")
	h, p, err := net.SplitHostPort(s)
	if err != nil {
		t.Fatal(err)
	}
	return h, p
}