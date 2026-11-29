// Package workflow runs convert/transform node graphs. Nodes transform a string
// through a linear chain (base64, URL, hex, hash, JSON path, regex, JS via a
// goja sandbox with no net/fs, if/else, output). Passive graphs run on captured
// traffic and can create findings.
package workflow

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/dop251/goja"
)

// Node types.
const (
	TypeInput   = "input"
	TypeBase64  = "base64"
	TypeURL     = "url"
	TypeHex     = "hex"
	TypeHash    = "hash"
	TypeJSON    = "jsonpath"
	TypeRegex   = "regex"
	TypeJS      = "js"
	TypeIfElse  = "ifelse"
	TypeOutput  = "output"
)

// Node is one graph node. Value is the node configuration; Replacement is used
// by regex nodes.
type Node struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Value       string `json:"value"`
	Replacement string `json:"replacement"`
}

// Edge connects two nodes. Branch is "true"/"false" for if/else outputs.
type Edge struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Branch string `json:"branch"`
}

// Graph is a workflow.
type Graph struct {
	Nodes []Node `json:"nodes"`
	Edges []Edge `json:"edges"`
}

// Step records one node's transformation.
type Step struct {
	NodeID string `json:"nodeId"`
	Type   string `json:"type"`
	Input  string `json:"input"`
	Output string `json:"output"`
}

// Result is the outcome of a run.
type Result struct {
	Output string `json:"output"`
	Steps  []Step `json:"steps"`
}

// Run executes the graph starting from the input node (or the first node).
func Run(g Graph, input string) (*Result, error) {
	byID := make(map[string]Node, len(g.Nodes))
	for _, n := range g.Nodes {
		byID[n.ID] = n
	}
	start := ""
	for _, n := range g.Nodes {
		if n.Type == TypeInput {
			start = n.ID
			break
		}
	}
	if start == "" && len(g.Nodes) > 0 {
		start = g.Nodes[0].ID
	}
	if start == "" {
		return &Result{Output: input}, nil
	}

	res := &Result{}
	cur := input
	seen := map[string]bool{}
	id := start
	for id != "" && !seen[id] {
		seen[id] = true
		n, ok := byID[id]
		if !ok {
			break
		}
		out, _, branch, err := apply(n, cur)
		if err != nil {
			return nil, fmt.Errorf("node %s: %w", n.ID, err)
		}
		res.Steps = append(res.Steps, Step{NodeID: n.ID, Type: n.Type, Input: cur, Output: out})
		cur = out
		id = nextEdge(g, id, branch)
	}
	res.Output = cur
	return res, nil
}

func nextEdge(g Graph, from, branch string) string {
	for _, e := range g.Edges {
		if e.From != from {
			continue
		}
		if branch == "" || e.Branch == "" || e.Branch == branch {
			return e.To
		}
	}
	return ""
}

func apply(n Node, in string) (out, next, branch string, err error) {
	switch n.Type {
	case TypeInput, TypeOutput:
		return in, "", "", nil
	case TypeBase64:
		if strings.EqualFold(n.Value, "decode") {
			b, e := base64.StdEncoding.DecodeString(strings.TrimSpace(in))
			return string(b), "", "", e
		}
		return base64.StdEncoding.EncodeToString([]byte(in)), "", "", nil
	case TypeURL:
		if strings.EqualFold(n.Value, "decode") {
			s, e := url.QueryUnescape(in)
			return s, "", "", e
		}
		return url.QueryEscape(in), "", "", nil
	case TypeHex:
		if strings.EqualFold(n.Value, "decode") {
			b, e := hex.DecodeString(strings.TrimSpace(in))
			return string(b), "", "", e
		}
		return hex.EncodeToString([]byte(in)), "", "", nil
	case TypeHash:
		return hash(n.Value, in), "", "", nil
	case TypeJSON:
		return jsonPath(in, n.Value), "", "", nil
	case TypeRegex:
		re, e := regexp.Compile(n.Value)
		if e != nil {
			return in, "", "", e
		}
		return re.ReplaceAllString(in, n.Replacement), "", "", nil
	case TypeJS:
		vm := goja.New()
		if e := vm.Set("input", in); e != nil {
			return in, "", "", e
		}
		v, e := vm.RunString(n.Value)
		if e != nil {
			return in, "", "", e
		}
		return v.String(), "", "", nil
	case TypeIfElse:
		re, e := regexp.Compile(n.Value)
		if e != nil {
			return in, "", "", e
		}
		if re.MatchString(in) {
			return in, "", "true", nil
		}
		return in, "", "false", nil
	default:
		return in, "", "", fmt.Errorf("unknown node type %q", n.Type)
	}
}

func hash(algo, in string) string {
	switch strings.ToLower(algo) {
	case "md5":
		s := md5.Sum([]byte(in))
		return hex.EncodeToString(s[:])
	case "sha1":
		s := sha1.Sum([]byte(in))
		return hex.EncodeToString(s[:])
	default:
		s := sha256.Sum256([]byte(in))
		return hex.EncodeToString(s[:])
	}
}

// jsonPath extracts a value using a dotted path (e.g. "a.b.0.c").
func jsonPath(doc, path string) string {
	var v any
	if err := json.Unmarshal([]byte(doc), &v); err != nil {
		return ""
	}
	for _, part := range strings.Split(path, ".") {
		switch t := v.(type) {
		case map[string]any:
			v = t[part]
		case []any:
			var idx int
			if _, err := fmt.Sscanf(part, "%d", &idx); err != nil || idx < 0 || idx >= len(t) {
				return ""
			}
			v = t[idx]
		default:
			return ""
		}
	}
	switch t := v.(type) {
	case string:
		return t
	case nil:
		return ""
	default:
		b, _ := json.Marshal(t)
		return string(b)
	}
}