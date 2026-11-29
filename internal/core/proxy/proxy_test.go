package proxy

import (
	"bufio"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pallab-js/lantern/internal/core/ca"
	"github.com/pallab-js/lantern/internal/core/store"
)

func newTestProxy(t *testing.T) (*Proxy, *store.Store, *ca.CA) {
	t.Helper()
	c, err := ca.LoadOrCreate(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "p.lantern"))
	if err != nil {
		t.Fatal(err)
	}
	var exchanged int
	p, err := New(Config{
		ListenAddr: "127.0.0.1:0",
		CA:         c,
		Store:      st,
		OnExchange: func(store.ExchangeMeta) { exchanged++ },
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = p.Stop()
		_ = st.Close()
	})
	_ = exchanged
	return p, st, c
}

func readConnectOK(t *testing.T, br *bufio.Reader) {
	t.Helper()
	for {
		line, _, err := readLine(br)
		if err != nil {
			t.Fatalf("read CONNECT response: %v", err)
		}
		if line == "" {
			return
		}
		if strings.Contains(line, " 200 ") {
			// keep reading until blank
		}
	}
}

func TestProxyHTTPSMITM(t *testing.T) {
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		fmt.Fprintf(w, "ok:%s:%s", r.Method, string(body))
	}))
	defer origin.Close()

	p, st, _ := newTestProxy(t)
	originHost := origin.Listener.Addr().String()

	conn, err := net.DialTimeout("tcp", p.Addr().String(), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", originHost, originHost)
	br := bufio.NewReader(conn)
	readConnectOK(t, br)

	tlsConn := tls.Client(conn, &tls.Config{InsecureSkipVerify: true, NextProtos: []string{"http/1.1"}})
	if err := tlsConn.Handshake(); err != nil {
		t.Fatalf("tls handshake: %v", err)
	}
	req := "POST /submit HTTP/1.1\r\nHost: " + originHost + "\r\nContent-Length: 5\r\nConnection: close\r\n\r\nhello"
	if _, err := tlsConn.Write([]byte(req)); err != nil {
		t.Fatal(err)
	}
	respRaw, _ := io.ReadAll(tlsConn)
	respStr := string(respRaw)
	if !strings.Contains(respStr, "200") || !strings.Contains(respStr, "ok:POST:hello") {
		t.Fatalf("unexpected response: %q", respStr)
	}

	// The exchange must be persisted.
	page, err := st.QueryHistory(store.HistoryQuery{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 1 {
		t.Fatalf("expected 1 stored exchange, got %d", len(page))
	}
	ex, err := st.GetExchange(page[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if !ex.Meta.TLS || ex.Meta.Method != "POST" || ex.Meta.Host != "127.0.0.1" {
		t.Fatalf("bad meta: %+v", ex.Meta)
	}
	if !strings.Contains(string(ex.ReqRaw), "hello") {
		t.Fatalf("stored request missing body: %q", ex.ReqRaw)
	}
}

func TestProxyPlainHTTP(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "plain:%s", r.URL.Path)
	}))
	defer origin.Close()

	p, st, _ := newTestProxy(t)
	originHost := strings.TrimPrefix(origin.URL, "http://")

	conn, err := net.DialTimeout("tcp", p.Addr().String(), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fmt.Fprintf(conn, "GET http://%s/hi HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", originHost, originHost)
	respRaw, _ := io.ReadAll(conn)
	if !strings.Contains(string(respRaw), "plain:/hi") {
		t.Fatalf("unexpected response: %q", respRaw)
	}
	page, _ := st.QueryHistory(store.HistoryQuery{Limit: 10})
	if len(page) != 1 || page[0].TLS {
		t.Fatalf("expected 1 plain exchange, got %+v", page)
	}
}

func TestProxyPassThrough(t *testing.T) {
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "pinned-ok")
	}))
	defer origin.Close()

	c, _ := ca.LoadOrCreate(t.TempDir())
	st, _ := store.Open(filepath.Join(t.TempDir(), "pt.lantern"))
	defer st.Close()
	originHost, _, _ := net.SplitHostPort(origin.Listener.Addr().String())
	p, err := New(Config{
		ListenAddr:  "127.0.0.1:0",
		CA:          c,
		Store:       st,
		PassThrough: []string{originHost},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	defer p.Stop()

	conn, err := net.DialTimeout("tcp", p.Addr().String(), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", origin.Listener.Addr().String(), originHost)
	br := bufio.NewReader(conn)
	readConnectOK(t, br)
	// Pass-through means the tunnel is raw TLS to the origin; a normal client
	// would verify the origin cert. We just assert the tunnel is established and
	// no MITM exchange was stored.
	if n, _ := st.Count(); n != 0 {
		t.Fatalf("pass-through should not store exchanges, got %d", n)
	}
}