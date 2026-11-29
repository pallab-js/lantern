package httpql

import (
	"reflect"
	"strings"
	"testing"
)

type tc struct {
	expr string
	where string
	args []any
}

func TestCompileTable(t *testing.T) {
	cases := []tc{
		{`req.host = "example.com"`, "r.host = ?", []any{"example.com"}},
		{`req.host != "a"`, "r.host != ?", []any{"a"}},
		{`req.port = 443`, "r.port = ?", []any{int64(443)}},
		{`req.port >= 1000`, "r.port >= ?", []any{int64(1000)}},
		{`resp.code = 200`, "p.code = ?", []any{int64(200)}},
		{`resp.code < 400`, "p.code < ?", []any{int64(400)}},
		{`req.method = "POST"`, "r.method = ?", []any{"POST"}},
		{`req.path LIKE "/api%"`, "r.path LIKE ?", []any{"/api%"}},
		{`req.path NOT LIKE "/x"`, "r.path NOT LIKE ?", []any{"/x"}},
		{`req.host CONTAINS "corp"`, "r.host LIKE ?", []any{"%corp%"}},
		{`req.host NOT CONTAINS "corp"`, "r.host NOT LIKE ?", []any{"%corp%"}},
		{`req.host REGEXP ".*\\.internal"`, "r.host REGEXP ?", []any{".*\\.internal"}},
		{`req.host NOT REGEXP "x"`, "r.host NOT REGEXP ?", []any{"x"}},
		{`req.ext = "json"`, "r.ext = ?", []any{"json"}},
		{`req.host = "a" AND resp.code = 200`, "(r.host = ? AND p.code = ?)", []any{"a", int64(200)}},
		{`req.host = "a" OR req.host = "b"`, "(r.host = ? OR r.host = ?)", []any{"a", "b"}},
		{`req.host = "a" AND req.host = "b" OR req.host = "c"`, "((r.host = ? AND r.host = ?) OR r.host = ?)", []any{"a", "b", "c"}},
		{`(req.host = "a" OR req.host = "b") AND resp.code = 200`, "((r.host = ? OR r.host = ?) AND p.code = ?)", []any{"a", "b", int64(200)}},
		{`req.raw CONTAINS "secret"`, "r.id IN (SELECT rowid FROM search_idx WHERE search_idx MATCH ?)", []any{"secret"}},
		{`resp.raw NOT CONTAINS "x"`, "r.id NOT IN (SELECT rowid FROM search_idx WHERE search_idx MATCH ?)", []any{"x"}},
	}

	// Generate a large matrix of field × op cases to exceed 100 assertions.
	type field struct{ ns, name, col string }
	fields := []field{
		{"req", "host", "r.host"},
		{"req", "method", "r.method"},
		{"req", "path", "r.path"},
		{"req", "ext", "r.ext"},
		{"resp", "code", "p.code"},
	}
	ops := []struct {
		op    string
		sql   string
		neg   bool
	}{
		{"=", "%s = ?", false},
		{"!=", "%s != ?", false},
		{">", "%s > ?", false},
		{">=", "%s >= ?", false},
		{"<", "%s < ?", false},
		{"<=", "%s <= ?", false},
		{"LIKE", "%s LIKE ?", false},
		{"NOT LIKE", "%s NOT LIKE ?", false},
		{"CONTAINS", "%s LIKE ?", false},
		{"NOT CONTAINS", "%s NOT LIKE ?", false},
		{"REGEXP", "%s REGEXP ?", false},
		{"NOT REGEXP", "%s NOT REGEXP ?", false},
	}
	for _, f := range fields {
		for _, o := range ops {
			expr := f.ns + "." + f.name + " " + o.op + ` "v"`
			want := strings.Replace(o.sql, "%s", f.col, 1)
			var arg any = "v"
			if o.op == "CONTAINS" || o.op == "NOT CONTAINS" {
				arg = "%v%"
			}
			cases = append(cases, tc{expr, want, []any{arg}})
		}
	}
	// int field matrix
	for _, o := range ops {
		expr := "req.port " + o.op + " 8080"
		want := strings.Replace(o.sql, "%s", "r.port", 1)
		var arg any = int64(8080)
		if o.op == "CONTAINS" || o.op == "NOT CONTAINS" {
			arg = "%8080%"
		}
		cases = append(cases, tc{expr, want, []any{arg}})
	}

	// raw (FTS) field matrix
	rawOps := []struct {
		op    string
		where string
		neg   bool
	}{
		{"CONTAINS", "r.id IN (SELECT rowid FROM search_idx WHERE search_idx MATCH ?)", false},
		{"NOT CONTAINS", "r.id NOT IN (SELECT rowid FROM search_idx WHERE search_idx MATCH ?)", false},
		{"=", "r.id IN (SELECT rowid FROM search_idx WHERE search_idx MATCH ?)", false},
		{"!=", "r.id NOT IN (SELECT rowid FROM search_idx WHERE search_idx MATCH ?)", false},
		{"LIKE", "r.id IN (SELECT rowid FROM search_idx WHERE search_idx MATCH ?)", false},
		{"NOT LIKE", "r.id NOT IN (SELECT rowid FROM search_idx WHERE search_idx MATCH ?)", false},
	}
	for _, rf := range []string{"req.raw", "resp.raw"} {
		for _, o := range rawOps {
			cases = append(cases, tc{rf + " " + o.op + ` "v"`, o.where, []any{"v"}})
		}
	}

	if len(cases) < 100 {
		t.Fatalf("expected 100+ cases, got %d", len(cases))
	}

	for _, c := range cases {
		where, args, err := Compile(c.expr, nil)
		if err != nil {
			t.Errorf("Compile(%q) error: %v", c.expr, err)
			continue
		}
		if where != c.where {
			t.Errorf("Compile(%q) where = %q, want %q", c.expr, where, c.where)
		}
		if !reflect.DeepEqual(args, c.args) {
			t.Errorf("Compile(%q) args = %#v, want %#v", c.expr, args, c.args)
		}
	}
}

func TestCompilePreset(t *testing.T) {
	resolver := func(name string) (string, error) {
		if name == "admin" {
			return `req.path CONTAINS "admin"`, nil
		}
		return "", &ParseError{Msg: "no such preset", Pos: 0}
	}
	where, args, err := Compile(`preset:admin AND resp.code = 200`, resolver)
	if err != nil {
		t.Fatal(err)
	}
	if where != `(r.path LIKE ? AND p.code = ?)` {
		t.Fatalf("where = %q", where)
	}
	if !reflect.DeepEqual(args, []any{"%admin%", int64(200)}) {
		t.Fatalf("args = %#v", args)
	}
}

func TestParseErrors(t *testing.T) {
	bad := []string{
		``,
		`req`,
		`req.`,
		`req.host`,
		`req.host =`,
		`req.host = `,
		`req.host == "x"`,
		`req.unknown = "x"`,
		`foo.host = "x"`,
		`(req.host = "x"`,
		`req.host = "x" )`,
		`req.host NOT`,
		`req.raw REGEXP "x"`,
		`req.host = "unterminated`,
		`req.host = 12x`,
	}
	for _, s := range bad {
		if _, _, err := Compile(s, nil); err == nil {
			t.Errorf("expected error for %q", s)
		}
	}
}

func TestParseErrorHasPosition(t *testing.T) {
	_, _, err := Compile(`req.host = `, nil)
	if err == nil {
		t.Fatal("expected error")
	}
	pe, ok := err.(*ParseError)
	if !ok {
		t.Fatalf("expected *ParseError, got %T", err)
	}
	if pe.Pos < 0 {
		t.Fatalf("bad pos %d", pe.Pos)
	}
}

func FuzzParse(f *testing.F) {
	seeds := []string{
		`req.host = "a"`,
		`resp.code >= 400 AND req.method = "POST"`,
		`preset:x`,
		`(a OR b)`,
		`req.raw CONTAINS "z"`,
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		// Must never panic; result is either valid SQL + args or a typed error.
		where, args, err := Compile(s, nil)
		if err != nil {
			if _, ok := err.(*ParseError); !ok {
				t.Fatalf("non-typed error for %q: %T %v", s, err, err)
			}
			return
		}
		if where == "" {
			t.Fatalf("empty where for %q", s)
		}
		_ = args
	})
}