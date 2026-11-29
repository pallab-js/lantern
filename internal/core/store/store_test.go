package store

import (
	"path/filepath"
	"testing"
)

func openTemp(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "test.lantern"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestMigrateIdempotent(t *testing.T) {
	s := openTemp(t)
	// Reopen the same file; migrations must not error or duplicate.
	if _, err := Open(s.Path()); err != nil {
		t.Fatalf("reopen: %v", err)
	}
}

func TestInsertAndQueryHistory(t *testing.T) {
	s := openTemp(t)

	for i := 0; i < 5; i++ {
		id, err := s.InsertRequest(NewRequest{
			Source: "proxy", TLS: true, Host: "example.com", Port: 443,
			Method: "GET", Path: "/", HTTPVer: "HTTP/1.1",
			Raw: []byte("GET / HTTP/1.1\r\nHost: example.com\r\n\r\n"), InScope: true,
		})
		if err != nil {
			t.Fatalf("insert %d: %v", i, err)
		}
		if err := s.InsertResponse(NewResponse{
			RequestID: id, Code: 200, Raw: []byte("HTTP/1.1 200 OK\r\n\r\n"), RoundtripMs: 12,
		}); err != nil {
			t.Fatalf("insert resp %d: %v", i, err)
		}
	}

	// Newest page (limit 2) should be ids 5,4.
	page, err := s.QueryHistory(HistoryQuery{Limit: 2})
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(page) != 2 || page[0].ID != 5 || page[1].ID != 4 {
		t.Fatalf("unexpected first page: %+v", page)
	}
	if page[0].Code != 200 || page[0].RespLen == 0 {
		t.Fatalf("expected joined response data: %+v", page[0])
	}

	// Next page using cursor = last id (4) should be ids 3,2.
	page2, err := s.QueryHistory(HistoryQuery{Cursor: page[1].ID, Limit: 2})
	if err != nil {
		t.Fatalf("query2: %v", err)
	}
	if len(page2) != 2 || page2[0].ID != 3 || page2[1].ID != 2 {
		t.Fatalf("unexpected second page: %+v", page2)
	}
}

func TestGetExchangeRaw(t *testing.T) {
	s := openTemp(t)
	req := []byte("POST /x HTTP/1.1\r\nHost: h\r\nContent-Length: 2\r\n\r\nhi")
	id, err := s.InsertRequest(NewRequest{
		Source: "proxy", Host: "h", Port: 80, Method: "POST", Path: "/x", Raw: req,
	})
	if err != nil {
		t.Fatal(err)
	}
	resp := []byte("HTTP/1.1 201 Created\r\nContent-Length: 0\r\n\r\n")
	if err := s.InsertResponse(NewResponse{RequestID: id, Code: 201, Raw: resp}); err != nil {
		t.Fatal(err)
	}
	ex, err := s.GetExchange(id)
	if err != nil {
		t.Fatal(err)
	}
	if string(ex.ReqRaw) != string(req) || string(ex.RespRaw) != string(resp) {
		t.Fatalf("raw mismatch: req=%q resp=%q", ex.ReqRaw, ex.RespRaw)
	}
	if ex.Meta.Code != 201 {
		t.Fatalf("code = %d", ex.Meta.Code)
	}
}

func TestCountAndHostFilter(t *testing.T) {
	s := openTemp(t)
	mk := func(host string) {
		if _, err := s.InsertRequest(NewRequest{Source: "proxy", Host: host, Port: 80, Method: "GET", Path: "/", Raw: []byte("x")}); err != nil {
			t.Fatal(err)
		}
	}
	mk("a.com")
	mk("b.com")
	mk("a.com")

	n, _ := s.Count()
	if n != 3 {
		t.Fatalf("count = %d", n)
	}
	page, err := s.QueryHistory(HistoryQuery{Host: "a.com", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 2 {
		t.Fatalf("host filter returned %d", len(page))
	}
}