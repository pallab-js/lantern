package core_test

import (
	"context"
	"net/http"
	"net"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/pallab-js/lantern/internal/core"
	"github.com/pallab-js/lantern/internal/core/rawhttp"
	"github.com/pallab-js/lantern/internal/core/store"
)

// TestDogfoodEndToEnd drives the real core through a full session:
// browse (proxy) -> search (HTTPQL) -> replay -> report (finding + markdown).
func TestDogfoodEndToEnd(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("hello from origin"))
	}))
	defer origin.Close()
	ou, _ := url.Parse(origin.URL)

	c := core.New()
	if err := c.StartProxy(core.ProxyConfig{
		ListenAddr:  "127.0.0.1:0",
		ProjectPath: t.TempDir() + "/project.lantern",
	}); err != nil {
		t.Fatalf("start proxy: %v", err)
	}
	defer func() { _ = c.StopProxy() }()

	status := c.ProxyStatus()
	if !status.Running {
		t.Fatal("proxy not running")
	}
	_, proxyPort, _ := net.SplitHostPort(status.Addr)

	// Browse: send a plain absolute-form request through the proxy.
	raw := "GET http://" + ou.Host + "/hello HTTP/1.1\r\nHost: " + ou.Host + "\r\n\r\n"
	res, err := rawhttp.Send(context.Background(), rawhttp.Target{
		Host: "127.0.0.1", Port: proxyPort,
	}, []byte(raw), rawhttp.Options{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("browse: %v", err)
	}
	if !strings.Contains(string(res.RespRaw), "hello from origin") {
		t.Fatalf("unexpected response: %s", res.RespRaw)
	}

	// Wait for the batched history flush.
	var metas []store.ExchangeMeta
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		metas, _ = c.History(0, 10, "")
		if len(metas) > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(metas) == 0 {
		t.Fatal("history empty after browse")
	}

	// Search via HTTPQL.
	found, err := c.Search("resp.code = 200", 0, 10)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(found) == 0 {
		t.Fatal("search returned no rows")
	}

	// Replay the request directly to the origin.
	rr, err := c.ReplaySend(ou.Hostname(), ou.Port(), false,
		[]byte("GET /hello HTTP/1.1\r\nHost: "+ou.Host+"\r\n\r\n"), true, 0)
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if rr.Code != 200 {
		t.Fatalf("replay code = %d", rr.Code)
	}

	// Report: create a finding and export markdown.
	if _, err := c.CreateFinding(store.Finding{
		RequestID: metas[0].ID, Title: "Smoke finding", Severity: "info",
	}); err != nil {
		t.Fatalf("create finding: %v", err)
	}
	md, err := c.Export("markdown", nil)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if !strings.Contains(md, "Smoke finding") {
		t.Fatalf("markdown missing finding:\n%s", md)
	}
}