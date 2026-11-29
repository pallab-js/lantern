// Package rules applies ordered match & replace rules to raw HTTP requests and
// responses. Rules operate on a named section (request/status line, headers, or
// body) using either a plain string or a regular expression with capture-group
// expansion. When a body is rewritten the Content-Length header is recalculated.
package rules

import (
	"bytes"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/pallab-js/lantern/internal/core/store"
)

// Engine holds an ordered set of rules.
type Engine struct {
	rules []store.Rule
}

// New builds an Engine from rules (order is normalized by Ord).
func New(rs []store.Rule) *Engine {
	cp := append([]store.Rule(nil), rs...)
	sort.SliceStable(cp, func(i, j int) bool { return cp[i].Ord < cp[j].Ord })
	return &Engine{rules: cp}
}

// Empty reports whether there are no enabled rules.
func (e *Engine) Empty() bool {
	if e == nil {
		return true
	}
	for _, r := range e.rules {
		if r.Enabled {
			return false
		}
	}
	return true
}

// ApplyRequest rewrites a raw request. It returns the (possibly new) bytes and
// whether anything changed. scopeOnly rules are skipped when inScope is false.
func (e *Engine) ApplyRequest(raw []byte, inScope bool) ([]byte, bool) {
	return e.apply(raw, inScope, true)
}

// ApplyResponse rewrites a raw response.
func (e *Engine) ApplyResponse(raw []byte, inScope bool) ([]byte, bool) {
	return e.apply(raw, inScope, false)
}

func (e *Engine) apply(raw []byte, inScope, request bool) ([]byte, bool) {
	if e == nil {
		return raw, false
	}
	out := raw
	changed := false
	for _, r := range e.rules {
		if !r.Enabled || (r.ScopeOnly && !inScope) {
			continue
		}
		if request != isRequestTarget(r.Target) {
			continue
		}
		next, ok := applyRule(out, r)
		if ok {
			out = next
			changed = true
		}
	}
	return out, changed
}

func isRequestTarget(target string) bool {
	return strings.HasPrefix(target, "req_")
}

func applyRule(raw []byte, r store.Rule) ([]byte, bool) {
	idx := bytes.Index(raw, []byte("\r\n\r\n"))
	head := raw
	var body []byte
	hasBody := idx >= 0
	if hasBody {
		head = raw[:idx]
		body = raw[idx+4:]
	}

	var section []byte
	var prefix, suffix []byte
	switch r.Target {
	case store.TargetReqLine, store.TargetRespStatus:
		if i := bytes.Index(head, []byte("\r\n")); i >= 0 {
			section, prefix, suffix = head[:i], nil, head[i:]
		} else {
			section, prefix, suffix = head, nil, nil
		}
	case store.TargetReqHeader, store.TargetRespHeader:
		if i := bytes.Index(head, []byte("\r\n")); i >= 0 {
			prefix, section = head[:i+2], head[i+2:]
		} else {
			prefix, section = head, nil
		}
	case store.TargetReqBody, store.TargetRespBody:
		section = body
	default:
		return raw, false
	}

	newSection, ok := replace(section, r)
	if !ok {
		return raw, false
	}

	var newHead []byte
	switch r.Target {
	case store.TargetReqLine, store.TargetRespStatus:
		newHead = append(append(append([]byte{}, prefix...), newSection...), suffix...)
	case store.TargetReqHeader, store.TargetRespHeader:
		newHead = append(append([]byte{}, prefix...), newSection...)
	case store.TargetReqBody, store.TargetRespBody:
		newHead = head
		body = newSection
		if hasBody {
			newHead = setContentLength(head, len(body))
		}
	}

	out := newHead
	if hasBody {
		out = append(append(append([]byte{}, newHead...), '\r', '\n', '\r', '\n'), body...)
	}
	return out, true
}

func replace(section []byte, r store.Rule) ([]byte, bool) {
	if r.IsRegex {
		re, err := regexp.Compile(r.Matcher)
		if err != nil {
			return section, false
		}
		if !re.Match(section) {
			return section, false
		}
		return re.ReplaceAll(section, []byte(r.Replacement)), true
	}
	if r.Matcher == "" || !bytes.Contains(section, []byte(r.Matcher)) {
		return section, false
	}
	return bytes.ReplaceAll(section, []byte(r.Matcher), []byte(r.Replacement)), true
}

// setContentLength updates an existing Content-Length header to n. If no such
// header exists the head is returned unchanged (chunked/close-delimited bodies
// are left alone).
func setContentLength(head []byte, n int) []byte {
	lines := bytes.Split(head, []byte("\r\n"))
	for i, ln := range lines {
		name, _, ok := splitHeaderLine(ln)
		if ok && strings.EqualFold(name, "content-length") {
			lines[i] = []byte("Content-Length: " + strconv.Itoa(n))
			return bytes.Join(lines, []byte("\r\n"))
		}
	}
	return head
}

func splitHeaderLine(ln []byte) (name, value string, ok bool) {
	i := bytes.IndexByte(ln, ':')
	if i < 0 {
		return "", "", false
	}
	return string(ln[:i]), strings.TrimSpace(string(ln[i+1:])), true
}