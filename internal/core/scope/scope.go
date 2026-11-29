// Package scope decides whether a request host is in scope using ordered
// allow/deny host globs. With no rules everything is in scope. A matching deny
// rule always wins; otherwise a matching allow rule is required if any allow
// rules exist.
package scope

import (
	"path"
	"strings"

	"github.com/pallab-js/lantern/internal/core/store"
)

// Engine evaluates scope rules.
type Engine struct {
	allow []string
	deny  []string
}

// New builds an Engine from scope rules.
func New(rs []store.ScopeRule) *Engine {
	e := &Engine{}
	for _, r := range rs {
		switch strings.ToLower(r.Kind) {
		case "allow":
			e.allow = append(e.allow, r.Pattern)
		case "deny":
			e.deny = append(e.deny, r.Pattern)
		}
	}
	return e

}

// Empty reports whether no rules are configured (everything is in scope).
func (e *Engine) Empty() bool {
	return e == nil || (len(e.allow) == 0 && len(e.deny) == 0)
}

// InScope reports whether host is in scope.
func (e *Engine) InScope(host string) bool {
	if e.Empty() {
		return true
	}
	host = strings.ToLower(host)
	for _, p := range e.deny {
		if match(p, host) {
			return false
		}
	}
	if len(e.allow) == 0 {
		return true
	}
	for _, p := range e.allow {
		if match(p, host) {
			return true
		}
	}
	return false
}

// match reports whether host matches a glob pattern. Patterns are matched
// case-insensitively against the host; `*` matches any sequence (including
// dots) and `?` matches a single character.
func match(pattern, host string) bool {
	pattern = strings.ToLower(pattern)
	if pattern == "*" {
		return true
	}
	if ok, err := path.Match(pattern, host); err == nil && ok {
		return true
	}
	return pattern == host
}