package rules

import (
	"strings"
	"testing"

	"github.com/pallab-js/lantern/internal/core/store"
)

func req(body string) []byte {
	return []byte("POST /x HTTP/1.1\r\nHost: a\r\nContent-Length: " +
		itoa(len(body)) + "\r\n\r\n" + body)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func TestPlainReplaceBodyRecalculatesLength(t *testing.T) {
	e := New([]store.Rule{{
		Name: "r", Enabled: true, Target: store.TargetReqBody,
		Matcher: "secret", Replacement: "X", Ord: 0,
	}})
	out, changed := e.ApplyRequest(req("a secret value"), true)
	if !changed {
		t.Fatal("expected change")
	}
	s := string(out)
	if !strings.Contains(s, "X") || strings.Contains(s, "secret") {
		t.Fatalf("body not replaced: %s", s)
	}
	if !strings.Contains(s, "Content-Length: 9") {
		t.Fatalf("content-length not recalculated: %s", s)
	}
}

func TestRegexGroups(t *testing.T) {
	e := New([]store.Rule{{
		Name: "r", Enabled: true, Target: store.TargetReqHeader, IsRegex: true,
		Matcher: `Host: (\w+)`, Replacement: "Host: ${1}.local", Ord: 0,
	}})
	out, changed := e.ApplyRequest(req("x"), true)
	if !changed {
		t.Fatal("expected change")
	}
	if !strings.Contains(string(out), "Host: a.local") {
		t.Fatalf("group expansion failed: %s", out)
	}
}

func TestOrdering(t *testing.T) {
	// ord 1 runs before ord 0 in the slice; engine must sort by Ord.
	e := New([]store.Rule{
		{Name: "second", Enabled: true, Target: store.TargetReqBody, Matcher: "B", Replacement: "C", Ord: 1},
		{Name: "first", Enabled: true, Target: store.TargetReqBody, Matcher: "A", Replacement: "B", Ord: 0},
	})
	out, _ := e.ApplyRequest(req("A"), true)
	if !strings.HasSuffix(string(out), "C") {
		t.Fatalf("ordering wrong: %s", out)
	}
}

func TestScopeOnlySkipped(t *testing.T) {
	e := New([]store.Rule{{
		Name: "r", Enabled: true, Target: store.TargetReqBody, ScopeOnly: true,
		Matcher: "a", Replacement: "b", Ord: 0,
	}})
	if _, changed := e.ApplyRequest(req("a"), false); changed {
		t.Fatal("scopeOnly rule must be skipped when out of scope")
	}
	if _, changed := e.ApplyRequest(req("a"), true); !changed {
		t.Fatal("scopeOnly rule must apply when in scope")
	}
}

func TestResponseStatusLine(t *testing.T) {
	e := New([]store.Rule{{
		Name: "r", Enabled: true, Target: store.TargetRespStatus,
		Matcher: "500", Replacement: "200", Ord: 0,
	}})
	raw := []byte("HTTP/1.1 500 Internal Server Error\r\nContent-Length: 0\r\n\r\n")
	out, changed := e.ApplyResponse(raw, true)
	if !changed || !strings.HasPrefix(string(out), "HTTP/1.1 200") {
		t.Fatalf("status not rewritten: %s", out)
	}
}

func TestInvalidRegexNoChange(t *testing.T) {
	e := New([]store.Rule{{
		Name: "r", Enabled: true, Target: store.TargetReqBody, IsRegex: true,
		Matcher: "(", Replacement: "x", Ord: 0,
	}})
	if _, changed := e.ApplyRequest(req("a"), true); changed {
		t.Fatal("invalid regex must not change bytes")
	}
}