package scope

import (
	"testing"

	"github.com/pallab-js/lantern/internal/core/store"
)

func TestEmptyAllowsEverything(t *testing.T) {
	e := New(nil)
	if !e.InScope("anything.test") {
		t.Fatal("empty scope must allow all")
	}
}

func TestAllowGlobs(t *testing.T) {
	e := New([]store.ScopeRule{
		{Kind: "allow", Pattern: "*.example.com"},
		{Kind: "allow", Pattern: "localhost"},
	})
	cases := map[string]bool{
		"api.example.com": true,
		"example.com":     false,
		"localhost":       true,
		"evil.test":       false,
	}
	for host, want := range cases {
		if got := e.InScope(host); got != want {
			t.Errorf("InScope(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestDenyWins(t *testing.T) {
	e := New([]store.ScopeRule{
		{Kind: "allow", Pattern: "*.example.com"},
		{Kind: "deny", Pattern: "blocked.example.com"},
	})
	if e.InScope("blocked.example.com") {
		t.Fatal("deny must override allow")
	}
	if !e.InScope("api.example.com") {
		t.Fatal("allow should match")
	}
}

func TestCaseInsensitive(t *testing.T) {
	e := New([]store.ScopeRule{{Kind: "allow", Pattern: "*.Example.COM"}})
	if !e.InScope("API.example.com") {
		t.Fatal("host match must be case-insensitive")
	}
}