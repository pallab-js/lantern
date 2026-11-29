// Package httpql implements the HTTPQL lexer, Pratt parser, AST and SQL
// compiler with bound parameters.
package httpql

import (
	"fmt"
	"strconv"
	"strings"
)

// Kind is a token kind.
type Kind int

const (
	EOF Kind = iota
	LPAREN
	RPAREN
	DOT
	COLON
	STRING
	INT
	IDENT
	OP
	AND
	OR
	NOT
	LIKE
	REGEXP
	CONTAINS
)

// Token is a lexed token with a byte position for error reporting.
type Token struct {
	Kind Kind
	Text string
	Int  int64
	Pos  int
}

// ParseError is a typed error with a byte position.
type ParseError struct {
	Msg string
	Pos int
}

func (e *ParseError) Error() string { return fmt.Sprintf("%s at %d", e.Msg, e.Pos) }

func errf(pos int, format string, args ...any) *ParseError {
	return &ParseError{Msg: fmt.Sprintf(format, args...), Pos: pos}
}

// --- Lexer ---

func lex(src string) ([]Token, error) {
	var toks []Token
	i := 0
	n := len(src)
	for i < n {
		c := src[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '(':
			toks = append(toks, Token{Kind: LPAREN, Text: "(", Pos: i})
			i++
		case c == ')':
			toks = append(toks, Token{Kind: RPAREN, Text: ")", Pos: i})
			i++
		case c == '.':
			toks = append(toks, Token{Kind: DOT, Text: ".", Pos: i})
			i++
		case c == ':':
			toks = append(toks, Token{Kind: COLON, Text: ":", Pos: i})
			i++
		case c == '"' || c == '\'':
			quote := c
			start := i
			i++
			var b strings.Builder
			for i < n && src[i] != quote {
				if src[i] == '\\' && i+1 < n {
					i++
					switch src[i] {
					case 'n':
						b.WriteByte('\n')
					case 't':
						b.WriteByte('\t')
					default:
						b.WriteByte(src[i])
					}
					i++
					continue
				}
				b.WriteByte(src[i])
				i++
			}
			if i >= n {
				return nil, errf(start, "unterminated string")
			}
			i++ // closing quote
			toks = append(toks, Token{Kind: STRING, Text: b.String(), Pos: start})
		case c >= '0' && c <= '9':
			start := i
			for i < n && src[i] >= '0' && src[i] <= '9' {
				i++
			}
			v, _ := strconv.ParseInt(src[start:i], 10, 64)
			toks = append(toks, Token{Kind: INT, Text: src[start:i], Int: v, Pos: start})
		case isIdentStart(c):
			start := i
			for i < n && isIdentPart(src[i]) {
				i++
			}
			word := src[start:i]
			toks = append(toks, keywordToken(word, start))
		case c == '=' || c == '!' || c == '<' || c == '>':
			start := i
			two := ""
			if i+1 < n {
				two = src[i : i+2]
			}
			switch two {
			case "!=", "<>", ">=", "<=":
				toks = append(toks, Token{Kind: OP, Text: two, Pos: start})
				i += 2
			default:
				toks = append(toks, Token{Kind: OP, Text: string(c), Pos: start})
				i++
			}
		default:
			return nil, errf(i, "unexpected character %q", string(c))
		}
	}
	toks = append(toks, Token{Kind: EOF, Pos: n})
	return toks, nil
}

func keywordToken(w string, pos int) Token {
	switch strings.ToUpper(w) {
	case "AND":
		return Token{Kind: AND, Text: w, Pos: pos}
	case "OR":
		return Token{Kind: OR, Text: w, Pos: pos}
	case "NOT":
		return Token{Kind: NOT, Text: w, Pos: pos}
	case "LIKE":
		return Token{Kind: LIKE, Text: w, Pos: pos}
	case "REGEXP":
		return Token{Kind: REGEXP, Text: w, Pos: pos}
	case "CONTAINS":
		return Token{Kind: CONTAINS, Text: w, Pos: pos}
	default:
		return Token{Kind: IDENT, Text: w, Pos: pos}
	}
}

func isIdentStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
func isIdentPart(c byte) bool {
	return isIdentStart(c) || (c >= '0' && c <= '9')
}

// --- AST ---

// Expr is a parsed HTTPQL expression node.
type Expr interface{ isExpr() }

// Binary is a boolean AND/OR combination.
type Binary struct {
	Op   string // "AND" or "OR"
	L, R Expr
}

func (*Binary) isExpr() {}

// Clause is a single namespace.field op value predicate.
type Clause struct {
	Ns     string
	Field  string
	Op     string
	Value  string
	IsInt  bool
	IntVal int64
	Pos    int
}

func (*Clause) isExpr() {}

// Preset references a saved filter by name or alias.
type Preset struct {
	Name string
	Pos  int
}

func (*Preset) isExpr() {}

// --- Parser (Pratt / recursive descent) ---

type parser struct {
	toks []Token
	i    int
}

// Parse parses src into an AST.
func Parse(src string) (Expr, error) {
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	if p.peek().Kind == EOF {
		return nil, errf(0, "empty expression")
	}
	e, err := p.parseOr()
	if err != nil {
		return nil, err
	}
	if p.peek().Kind != EOF {
		return nil, errf(p.peek().Pos, "unexpected token %q", p.peek().Text)
	}
	return e, nil
}

func (p *parser) peek() Token { return p.toks[p.i] }
func (p *parser) next() Token { t := p.toks[p.i]; p.i++; return t }

func (p *parser) parseOr() (Expr, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.peek().Kind == OR {
		p.next()
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		left = &Binary{Op: "OR", L: left, R: right}
	}
	return left, nil
}

func (p *parser) parseAnd() (Expr, error) {
	left, err := p.parseAtom()
	if err != nil {
		return nil, err
	}
	for p.peek().Kind == AND {
		p.next()
		right, err := p.parseAtom()
		if err != nil {
			return nil, err
		}
		left = &Binary{Op: "AND", L: left, R: right}
	}
	return left, nil
}

func (p *parser) parseAtom() (Expr, error) {
	if p.peek().Kind == LPAREN {
		p.next()
		e, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		if p.peek().Kind != RPAREN {
			return nil, errf(p.peek().Pos, "expected )")
		}
		p.next()
		return e, nil
	}
	return p.parseClause()
}

func (p *parser) parseClause() (Expr, error) {
	// preset:name | preset:alias
	if p.peek().Kind == IDENT && strings.EqualFold(p.peek().Text, "preset") {
		save := p.i
		p.next()
		if p.peek().Kind == COLON {
			p.next()
			v := p.peek()
			if v.Kind != IDENT && v.Kind != STRING {
				return nil, errf(v.Pos, "expected preset name")
			}
			p.next()
			return &Preset{Name: v.Text, Pos: save}, nil
		}
		p.i = save // not a preset; fall through to namespace.field
	}

	ns := p.peek()
	if ns.Kind != IDENT {
		return nil, errf(ns.Pos, "expected namespace (req/resp)")
	}
	p.next()
	if p.peek().Kind != DOT {
		return nil, errf(p.peek().Pos, "expected . after namespace")
	}
	p.next()
	field := p.peek()
	if field.Kind != IDENT {
		return nil, errf(field.Pos, "expected field name")
	}
	p.next()

	op, err := p.parseOp()
	if err != nil {
		return nil, err
	}
	val := p.peek()
	c := &Clause{Ns: strings.ToLower(ns.Text), Field: strings.ToLower(field.Text), Op: op, Pos: ns.Pos}
	switch val.Kind {
	case STRING:
		c.Value = val.Text
		p.next()
	case INT:
		c.IsInt = true
		c.IntVal = val.Int
		p.next()
	default:
		return nil, errf(val.Pos, "expected value")
	}
	return c, nil
}

func (p *parser) parseOp() (string, error) {
	t := p.peek()
	switch t.Kind {
	case OP:
		p.next()
		return t.Text, nil
	case LIKE:
		p.next()
		return "like", nil
	case REGEXP:
		p.next()
		return "regex", nil
	case CONTAINS:
		p.next()
		return "cont", nil
	case NOT:
		p.next()
		switch p.peek().Kind {
		case LIKE:
			p.next()
			return "nlike", nil
		case REGEXP:
			p.next()
			return "nregex", nil
		case CONTAINS:
			p.next()
			return "ncont", nil
		default:
			return "", errf(p.peek().Pos, "expected LIKE/REGEXP/CONTAINS after NOT")
		}
	default:
		return "", errf(t.Pos, "expected operator")
	}
}