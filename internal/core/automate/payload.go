package automate

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"os"
	"strconv"
)

// RangeSpec is an inclusive integer range payload source.
type RangeSpec struct {
	From int `json:"from"`
	To   int `json:"to"`
}

// PayloadConfig describes where payload values come from and how they are
// processed. Lists is a map of placeholder name to values; when more than one
// list is present the cases are the cartesian product (matrix). Values/Range/
// File apply to the first placeholder when Lists is empty.
type PayloadConfig struct {
	Lists     map[string][]string `json:"lists"`
	Values    []string            `json:"values"`
	Range     *RangeSpec          `json:"range"`
	File      string              `json:"file"`
	Processor string              `json:"processor"` // identity|base64|urlencode
}

// Cases expands the configuration into one value map per request. names is the
// ordered placeholder list from the template.
func (p PayloadConfig) Cases(names []string) ([]map[string]string, error) {
	if len(names) == 0 {
		// No placeholders: a single request with the template as-is.
		return []map[string]string{{}}, nil
	}
	proc := processor(p.Processor)

	if len(p.Lists) > 0 {
		keys := make([]string, 0, len(p.Lists))
		for k := range p.Lists {
			keys = append(keys, k)
		}
		lists := make([][]string, len(keys))
		for i, k := range keys {
			lists[i] = applyAll(proc, p.Lists[k])
		}
		combos := cartesian(lists)
		out := make([]map[string]string, 0, len(combos))
		for _, combo := range combos {
			m := make(map[string]string, len(keys))
			for i, k := range keys {
				m[k] = combo[i]
			}
			out = append(out, m)
		}
		return out, nil
	}

	values, err := p.singleValues()
	if err != nil {
		return nil, err
	}
	values = applyAll(proc, values)
	out := make([]map[string]string, 0, len(values))
	for _, v := range values {
		out = append(out, map[string]string{names[0]: v})
	}
	return out, nil
}

func (p PayloadConfig) singleValues() ([]string, error) {
	switch {
	case len(p.Values) > 0:
		return p.Values, nil
	case p.Range != nil:
		if p.Range.To < p.Range.From {
			return nil, fmt.Errorf("range to < from")
		}
		var out []string
		for i := p.Range.From; i <= p.Range.To; i++ {
			out = append(out, strconv.Itoa(i))
		}
		return out, nil
	case p.File != "":
		data, err := os.ReadFile(p.File)
		if err != nil {
			return nil, fmt.Errorf("read payload file: %w", err)
		}
		return splitLines(data), nil
	default:
		return nil, fmt.Errorf("no payload source configured")
	}
}

func applyAll(f func(string) string, in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = f(s)
	}
	return out
}

func processor(name string) func(string) string {
	switch name {
	case "base64":
		return func(s string) string {
			return base64.StdEncoding.EncodeToString([]byte(s))
		}
	case "urlencode":
		return url.QueryEscape
	default:
		return func(s string) string { return s }
	}
}

func cartesian(lists [][]string) [][]string {
	if len(lists) == 0 {
		return nil
	}
	out := [][]string{{}}
	for _, list := range lists {
		var next [][]string
		for _, prefix := range out {
			for _, v := range list {
				combo := append(append([]string{}, prefix...), v)
				next = append(next, combo)
			}
		}
		out = next
	}
	return out
}