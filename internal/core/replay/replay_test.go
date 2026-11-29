package replay

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"

	"github.com/pallab-js/lantern/internal/core/store"
)

func newStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func targetOf(t *testing.T, raw string) Target {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	port := u.Port()
	if port == "" {
		port = "80"
	}
	return Target{Host: u.Hostname(), Port: port, TLS: u.Scheme == "https"}
}

func TestSendStoresExchange(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("nope"))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("hello"))
	}))
	defer srv.Close()

	st := newStore(t)
	tgt := targetOf(t, srv.URL)

	tests := []struct {
		name     string
		raw      string
		wantCode int
	}{
		{"ok", "GET / HTTP/1.1\r\nHost: x\r\n\r\n", http.StatusOK},
		{"missing", "GET /missing HTTP/1.1\r\nHost: x\r\n\r\n", http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := Send(context.Background(), st, 0, tgt, []byte(tt.raw), true)
			if err != nil {
				t.Fatalf("send: %v", err)
			}
			if res.Code != tt.wantCode {
				t.Fatalf("code = %d, want %d", res.Code, tt.wantCode)
			}
			if len(res.RespRaw) == 0 {
				t.Fatal("empty response raw")
			}
			if res.RequestID == 0 {
				t.Fatal("request id not recorded")
			}
		})
	}
}

func TestSendLinksSessionEntry(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	st := newStore(t)
	sid, err := st.CreateSession(store.Session{Name: "s"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	raw := []byte("GET / HTTP/1.1\r\nHost: x\r\n\r\n")
	res, err := Send(context.Background(), st, sid, targetOf(t, srv.URL), raw, true)
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	entries, err := st.ListEntries(sid)
	if err != nil {
		t.Fatalf("list entries: %v", err)
	}
	if len(entries) != 1 || entries[0] != res.RequestID {
		t.Fatalf("entries = %v, want [%d]", entries, res.RequestID)
	}
}