package export

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/pallab-js/lantern/internal/core/store"
)

func sample() *store.Exchange {
	return &store.Exchange{
		Meta: store.ExchangeMeta{
			ID: 1, TLS: false, Host: "example.com", Port: 80, Method: "POST",
			Path: "/x", Code: 200, RoundtripMs: 12,
		},
		ReqRaw: []byte("POST /x HTTP/1.1\r\nHost: example.com\r\nContent-Type: text/plain\r\nContent-Length: 5\r\n\r\nhello"),
		RespRaw: []byte("HTTP/1.1 200 OK\r\nContent-Type: text/plain\r\nContent-Length: 2\r\n\r\nok"),
	}
}

func TestCurl(t *testing.T) {
	out := Curl(sample())
	for _, want := range []string{"curl -X POST", "http://example.com/x", "Content-Type: text/plain", "hello"} {
		if !strings.Contains(out, want) {
			t.Errorf("curl missing %q:\n%s", want, out)
		}
	}
}

func TestHARValidJSON(t *testing.T) {
	out := HAR([]*store.Exchange{sample()})
	var v map[string]any
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("HAR is not valid JSON: %v", err)
	}
	log := v["log"].(map[string]any)
	entries := log["entries"].([]any)
	if len(entries) != 1 {
		t.Fatalf("want 1 entry, got %d", len(entries))
	}
}

func TestMarkdown(t *testing.T) {
	ex := sample()
	f := store.Finding{ID: 1, RequestID: 1, Title: "XSS", Description: "reflected", Severity: "high"}
	out := Markdown([]store.Finding{f}, map[int64]*store.Exchange{1: ex})
	for _, want := range []string{"# Lantern Report", "## XSS", "**Severity:** high", "### Request"} {
		if !strings.Contains(out, want) {
			t.Errorf("markdown missing %q:\n%s", want, out)
		}
	}
}

func TestRaw(t *testing.T) {
	out := Raw(sample())
	if !strings.Contains(out, "hello") || !strings.Contains(out, "ok") {
		t.Fatalf("raw missing bodies: %s", out)
	}
}