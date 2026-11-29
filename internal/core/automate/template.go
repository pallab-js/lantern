// Package automate implements the fuzzer: template rendering, payload sources
// and processors, sequential/parallel/matrix strategies, and a worker pool with
// pause/resume/cancel and persisted results.
package automate

import (
	"regexp"
	"strings"
)

var placeholderRe = regexp.MustCompile(`§([^§]+)§`)

// Placeholders returns the ordered, de-duplicated placeholder names in a
// template (without the § delimiters).
func Placeholders(tmpl []byte) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range placeholderRe.FindAllSubmatch(tmpl, -1) {
		name := string(m[1])
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

// Render substitutes each §name§ placeholder with values[name]. Unknown
// placeholders are left intact.
func Render(tmpl []byte, values map[string]string) []byte {
	out := placeholderRe.ReplaceAllFunc(tmpl, func(m []byte) []byte {
		name := strings.TrimSuffix(strings.TrimPrefix(string(m), "§"), "§")
		if v, ok := values[name]; ok {
			return []byte(v)
		}
		return m
	})
	return out
}

// splitLines splits file content into non-empty trimmed lines.
func splitLines(data []byte) []string {
	var out []string
	for _, ln := range strings.Split(string(data), "\n") {
		ln = strings.TrimSpace(ln)
		if ln != "" {
			out = append(out, ln)
		}
	}
	return out
}