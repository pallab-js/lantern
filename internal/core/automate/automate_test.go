package automate

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/pallab-js/lantern/internal/core/store"
)

func TestPlaceholdersAndRender(t *testing.T) {
	tmpl := []byte("GET /?a=§x§&b=§y§ HTTP/1.1\r\nHost: h\r\n\r\n")
	names := Placeholders(tmpl)
	if len(names) != 2 || names[0] != "x" || names[1] != "y" {
		t.Fatalf("names = %v", names)
	}
	out := string(Render(tmpl, map[string]string{"x": "1", "y": "2"}))
	if !strings.Contains(out, "a=1&b=2") {
		t.Fatalf("render = %s", out)
	}
}

func TestPayloadValuesAndProcessor(t *testing.T) {
	p := PayloadConfig{Values: []string{"a", "b"}, Processor: "base64"}
	cases, err := p.Cases([]string{"x"})
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 2 || cases[0]["x"] != "YQ==" {
		t.Fatalf("cases = %v", cases)
	}
}

func TestPayloadRange(t *testing.T) {
	p := PayloadConfig{Range: &RangeSpec{From: 1, To: 3}}
	cases, _ := p.Cases([]string{"n"})
	if len(cases) != 3 || cases[2]["n"] != "3" {
		t.Fatalf("cases = %v", cases)
	}
}

func TestPayloadMatrix(t *testing.T) {
	p := PayloadConfig{Lists: map[string][]string{"a": {"1", "2"}, "b": {"x", "y"}}}
	cases, err := p.Cases([]string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 4 {
		t.Fatalf("want 4 combos, got %d: %v", len(cases), cases)
	}
}

func newStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(t.TempDir() + "/t.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func target(t *testing.T, raw string) (string, string) {
	u, _ := url.Parse(raw)
	return u.Hostname(), u.Port()
}

func TestRunSequentialPersists(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	host, port := target(t, srv.URL)
	st := newStore(t)

	r, err := (&Engine{}).Start(context.Background(), st, Config{
		Host: host, Port: port, Strategy: StrategySequential,
		Template: []byte("GET /?n=§n§ HTTP/1.1\r\nHost: h\r\n\r\n"),
		Payload:  PayloadConfig{Range: &RangeSpec{From: 1, To: 3}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Wait(); err != nil {
		t.Fatal(err)
	}
	res, err := st.ListAutomateResults(r.TaskID())
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 3 {
		t.Fatalf("want 3 results, got %d", len(res))
	}
}

func TestRunParallel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	host, port := target(t, srv.URL)
	st := newStore(t)

	r, err := (&Engine{}).Start(context.Background(), st, Config{
		Host: host, Port: port, Strategy: StrategyParallel, Concurrency: 4,
		Template: []byte("GET /?n=§n§ HTTP/1.1\r\nHost: h\r\n\r\n"),
		Payload:  PayloadConfig{Range: &RangeSpec{From: 1, To: 20}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Wait(); err != nil {
		t.Fatal(err)
	}
	res, _ := st.ListAutomateResults(r.TaskID())
	if len(res) != 20 {
		t.Fatalf("want 20 results, got %d", len(res))
	}
}

func TestCancel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(20 * time.Millisecond)
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	host, port := target(t, srv.URL)
	st := newStore(t)

	r, err := (&Engine{}).Start(context.Background(), st, Config{
		Host: host, Port: port, Strategy: StrategySequential, DelayMs: 5,
		Template: []byte("GET /?n=§n§ HTTP/1.1\r\nHost: h\r\n\r\n"),
		Payload:  PayloadConfig{Range: &RangeSpec{From: 1, To: 1000}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Cancel()
	if err := r.Wait(); err != ErrCancelled {
		t.Fatalf("want ErrCancelled, got %v", err)
	}
}

func TestPauseResume(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	host, port := target(t, srv.URL)
	st := newStore(t)

	r, _ := (&Engine{}).Start(context.Background(), st, Config{
		Host: host, Port: port, Strategy: StrategySequential, DelayMs: 2,
		Template: []byte("GET /?n=§n§ HTTP/1.1\r\nHost: h\r\n\r\n"),
		Payload:  PayloadConfig{Range: &RangeSpec{From: 1, To: 50}},
	}, nil)
	r.Pause()
	time.Sleep(20 * time.Millisecond)
	r.Resume()
	if err := r.Wait(); err != nil {
		t.Fatal(err)
	}
	res, _ := st.ListAutomateResults(r.TaskID())
	if len(res) != 50 {
		t.Fatalf("want 50 results, got %d", len(res))
	}
}