package proxy

import (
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

func TestInterceptDrop(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "should-not-reach")
	}))
	defer origin.Close()

	c, _ := ca.LoadOrCreate(t.TempDir())
	st, _ := store.Open(filepath.Join(t.TempDir(), "i.lantern"))
	defer st.Close()
	p, err := New(Config{
		ListenAddr: "127.0.0.1:0",
		CA:         c,
		Store:      st,
		Intercept: func(stage int, meta InterceptMeta, raw []byte) (int, []byte, bool) {
			if stage == InterceptRequest {
				return ActionDrop, nil, true
			}
			return ActionForward, nil, false
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	defer p.Stop()

	conn, _ := net.DialTimeout("tcp", p.Addr().String(), 5*time.Second)
	defer conn.Close()
	fmt.Fprintf(conn, "GET http://%s/ HTTP/1.1\r\nHost: %s\r\n\r\n", strings.TrimPrefix(origin.URL, "http://"), origin.Listener.Addr())
	_, _ = io.ReadAll(conn) // connection closed with no response

	if n, _ := st.Count(); n != 0 {
		t.Fatalf("dropped request should not be stored, got %d", n)
	}
}

func TestInterceptForwardEdit(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "path:%s", r.URL.Path)
	}))
	defer origin.Close()

	c, _ := ca.LoadOrCreate(t.TempDir())
	st, _ := store.Open(filepath.Join(t.TempDir(), "e.lantern"))
	defer st.Close()
	hostport := strings.TrimPrefix(origin.URL, "http://")
	p, err := New(Config{
		ListenAddr: "127.0.0.1:0",
		CA:         c,
		Store:      st,
		Intercept: func(stage int, meta InterceptMeta, raw []byte) (int, []byte, bool) {
			if stage != InterceptRequest {
				return ActionForward, nil, false
			}
			edited := strings.Replace(string(raw), "/original", "/edited", 1)
			return ActionForward, []byte(edited), true
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	defer p.Stop()

	conn, _ := net.DialTimeout("tcp", p.Addr().String(), 5*time.Second)
	defer conn.Close()
	fmt.Fprintf(conn, "GET http://%s/original HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", hostport, hostport)
	resp, _ := io.ReadAll(conn)
	if !strings.Contains(string(resp), "path:/edited") {
		t.Fatalf("edit not applied: %q", resp)
	}
	page, _ := st.QueryHistory(store.HistoryQuery{Limit: 5})
	if len(page) != 1 {
		t.Fatalf("expected 1 stored, got %d", len(page))
	}
	ex, _ := st.GetExchange(page[0].ID)
	if !strings.Contains(string(ex.ReqRaw), "/edited") {
		t.Fatalf("stored raw should reflect edit: %q", ex.ReqRaw)
	}
}