package workflow

import (
	"strings"
	"testing"
)

func TestBase64Roundtrip(t *testing.T) {
	g := Graph{Nodes: []Node{
		{ID: "1", Type: TypeInput},
		{ID: "2", Type: TypeBase64},
		{ID: "3", Type: TypeBase64, Value: "decode"},
		{ID: "4", Type: TypeOutput},
	}, Edges: []Edge{{From: "1", To: "2"}, {From: "2", To: "3"}, {From: "3", To: "4"}}}
	res, err := Run(g, "hello")
	if err != nil {
		t.Fatal(err)
	}
	if res.Output != "hello" {
		t.Fatalf("output = %q", res.Output)
	}
}

func TestHashAndJSON(t *testing.T) {
	g := Graph{Nodes: []Node{
		{ID: "1", Type: TypeInput},
		{ID: "2", Type: TypeJSON, Value: "user.name"},
		{ID: "3", Type: TypeHash, Value: "md5"},
	}, Edges: []Edge{{From: "1", To: "2"}, {From: "2", To: "3"}}}
	res, err := Run(g, `{"user":{"name":"bob"}}`)
	if err != nil {
		t.Fatal(err)
	}
	if res.Output != "9f9d51bc70ef21ca5c14f307980a29d8" {
		t.Fatalf("md5(bob) = %q", res.Output)
	}
}

func TestIfElseBranch(t *testing.T) {
	g := Graph{Nodes: []Node{
		{ID: "1", Type: TypeInput},
		{ID: "2", Type: TypeIfElse, Value: "secret"},
		{ID: "3", Type: TypeRegex, Value: "secret", Replacement: "X"},
		{ID: "4", Type: TypeOutput},
	}, Edges: []Edge{
		{From: "1", To: "2"},
		{From: "2", To: "3", Branch: "true"},
		{From: "2", To: "4", Branch: "false"},
	}}
	res, err := Run(g, "a secret value")
	if err != nil {
		t.Fatal(err)
	}
	if res.Output != "a X value" {
		t.Fatalf("output = %q", res.Output)
	}
}

func TestJSNode(t *testing.T) {
	g := Graph{Nodes: []Node{
		{ID: "1", Type: TypeInput},
		{ID: "2", Type: TypeJS, Value: "input.toUpperCase()"},
	}, Edges: []Edge{{From: "1", To: "2"}}}
	res, err := Run(g, "abc")
	if err != nil {
		t.Fatal(err)
	}
	if res.Output != "ABC" {
		t.Fatalf("output = %q", res.Output)
	}
}

func TestJSSandboxNoNet(t *testing.T) {
	g := Graph{Nodes: []Node{
		{ID: "1", Type: TypeInput},
		{ID: "2", Type: TypeJS, Value: "typeof fetch"},
	}, Edges: []Edge{{From: "1", To: "2"}}}
	res, err := Run(g, "x")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(res.Output) != "undefined" {
		t.Fatalf("sandbox leaked fetch: %q", res.Output)
	}
}