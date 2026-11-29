package httpql

import (
	"fmt"
)

// PresetResolver returns the HTTPQL expression for a preset name/alias.
type PresetResolver func(name string) (string, error)

// Compile parses and compiles an HTTPQL expression into a parameterized SQL
// WHERE fragment (without the leading WHERE) and its bound arguments. User
// values are always bound as parameters, never concatenated.
func Compile(src string, presets PresetResolver) (where string, args []any, err error) {
	expr, err := Parse(src)
	if err != nil {
		return "", nil, err
	}
	c := &compiler{presets: presets}
	w, err := c.expr(expr)
	if err != nil {
		return "", nil, err
	}
	return w, c.args, nil
}

type compiler struct {
	presets PresetResolver
	args    []any
}

func (c *compiler) expr(e Expr) (string, error) {
	switch n := e.(type) {
	case *Binary:
		l, err := c.expr(n.L)
		if err != nil {
			return "", err
		}
		r, err := c.expr(n.R)
		if err != nil {
			return "", err
		}
		return "(" + l + " " + n.Op + " " + r + ")", nil
	case *Clause:
		return c.clause(n)
	case *Preset:
		if c.presets == nil {
			return "", errf(n.Pos, "preset %q not available", n.Name)
		}
		expr, err := c.presets(n.Name)
		if err != nil {
			return "", errf(n.Pos, "preset %q: %v", n.Name, err)
		}
		sub, err := Parse(expr)
		if err != nil {
			return "", errf(n.Pos, "preset %q has invalid expression", n.Name)
		}
		return c.expr(sub)
	default:
		return "", errf(0, "unknown expression node")
	}
}

var columns = map[string]string{
	"req.host":   "r.host",
	"req.port":   "r.port",
	"req.method": "r.method",
	"req.path":   "r.path",
	"req.ext":    "r.ext",
	"resp.code":  "p.code",
}

func (c *compiler) clause(cl *Clause) (string, error) {
	key := cl.Ns + "." + cl.Field
	isRaw := key == "req.raw" || key == "resp.raw"

	col, ok := columns[key]
	if !ok && !isRaw {
		return "", errf(cl.Pos, "unknown field %q", key)
	}

	val := any(cl.Value)
	if cl.IsInt {
		val = cl.IntVal
	}

	if isRaw {
		return c.rawClause(cl, val)
	}

	switch cl.Op {
	case "=", "eq":
		c.args = append(c.args, val)
		return col + " = ?", nil
	case "!=", "ne", "<>":
		c.args = append(c.args, val)
		return col + " != ?", nil
	case ">", "gt":
		c.args = append(c.args, val)
		return col + " > ?", nil
	case ">=", "gte":
		c.args = append(c.args, val)
		return col + " >= ?", nil
	case "<", "lt":
		c.args = append(c.args, val)
		return col + " < ?", nil
	case "<=", "lte":
		c.args = append(c.args, val)
		return col + " <= ?", nil
	case "like":
		c.args = append(c.args, val)
		return col + " LIKE ?", nil
	case "nlike":
		c.args = append(c.args, val)
		return col + " NOT LIKE ?", nil
	case "cont":
		c.args = append(c.args, "%"+toStr(val)+"%")
		return col + " LIKE ?", nil
	case "ncont":
		c.args = append(c.args, "%"+toStr(val)+"%")
		return col + " NOT LIKE ?", nil
	case "regex":
		c.args = append(c.args, val)
		return col + " REGEXP ?", nil
	case "nregex":
		c.args = append(c.args, val)
		return col + " NOT REGEXP ?", nil
	default:
		return "", errf(cl.Pos, "unsupported operator %q", cl.Op)
	}
}

// rawClause compiles a predicate on req.raw / resp.raw via the FTS index.
func (c *compiler) rawClause(cl *Clause, val any) (string, error) {
	negate := false
	switch cl.Op {
	case "=", "eq", "like", "cont":
		// substring match via trigram FTS
	case "!=", "ne", "<>", "nlike", "ncont":
		negate = true
	case "regex", "nregex", ">", "gt", ">=", "gte", "<", "lt", "<=", "lte":
		return "", errf(cl.Pos, "operator %q not supported on raw fields", cl.Op)
	default:
		return "", errf(cl.Pos, "unsupported operator %q on raw", cl.Op)
	}
	c.args = append(c.args, toStr(val))
	sub := "r.id IN (SELECT rowid FROM search_idx WHERE search_idx MATCH ?)"
	if negate {
		sub = "r.id NOT IN (SELECT rowid FROM search_idx WHERE search_idx MATCH ?)"
	}
	return sub, nil
}

func toStr(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", v)
}

// Validate reports whether src parses and compiles with no preset resolver.
func Validate(src string) error {
	_, _, err := Compile(src, nil)
	return err
}