package store

import (
	"path/filepath"
	"testing"

	"github.com/pallab-js/lantern/internal/core/httpql"
)

func TestQueryHistoryWithHTTPQL(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "q.lantern"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	mk := func(host, method, body string) {
		id, err := s.InsertRequest(NewRequest{
			Source: "proxy", Host: host, Port: 80, Method: method, Path: "/",
			Raw: []byte(method + " / HTTP/1.1\r\nHost: " + host + "\r\n\r\n" + body),
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := s.InsertResponse(NewResponse{RequestID: id, Code: 200, Raw: []byte("HTTP/1.1 200 OK\r\n\r\n")}); err != nil {
			t.Fatal(err)
		}
	}
	mk("example.com", "POST", "secret-token-here")
	mk("other.com", "GET", "nothing")

	run := func(expr string) int {
		where, args, err := httpql.Compile(expr, s.GetPresetExpr)
		if err != nil {
			t.Fatalf("compile %q: %v", expr, err)
		}
		page, err := s.QueryHistory(HistoryQuery{Filter: where, Args: args, Limit: 10})
		if err != nil {
			t.Fatalf("query %q: %v", expr, err)
		}
		return len(page)
	}

	if n := run(`req.host = "example.com"`); n != 1 {
		t.Fatalf("host filter = %d, want 1", n)
	}
	if n := run(`req.method = "POST"`); n != 1 {
		t.Fatalf("method filter = %d, want 1", n)
	}
	if n := run(`req.raw CONTAINS "secret"`); n != 1 {
		t.Fatalf("raw FTS filter = %d, want 1", n)
	}
	if n := run(`resp.code = 200`); n != 2 {
		t.Fatalf("resp filter = %d, want 2", n)
	}
}

func TestPresets(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "p.lantern"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if _, err := s.InsertPreset("admin", "adm", `req.path CONTAINS "admin"`); err != nil {
		t.Fatal(err)
	}
	expr, err := s.GetPresetExpr("adm")
	if err != nil {
		t.Fatal(err)
	}
	if expr != `req.path CONTAINS "admin"` {
		t.Fatalf("expr = %q", expr)
	}
	list, err := s.ListPresets()
	if err != nil || len(list) != 1 || list[0].Name != "admin" {
		t.Fatalf("list = %+v err=%v", list, err)
	}
	if err := s.DeletePreset(list[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetPresetExpr("admin"); err == nil {
		t.Fatal("expected preset gone")
	}
}