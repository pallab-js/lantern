// Package export renders exchanges and findings into cURL, HAR, raw and
// Markdown formats. It is pure (no I/O) so it is trivially testable.
package export

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/pallab-js/lantern/internal/core/store"
)

// Curl renders one exchange as a runnable curl command.
func Curl(ex *store.Exchange) string {
	method, target, _, headers, body := parseRequest(ex.ReqRaw)
	scheme := "http"
	if ex.Meta.TLS {
		scheme = "https"
	}
	host := ex.Meta.Host
	if ex.Meta.Port != 0 && !defaultPort(scheme, ex.Meta.Port) {
		host = fmt.Sprintf("%s:%d", host, ex.Meta.Port)
	}
	url := fmt.Sprintf("%s://%s%s", scheme, host, target)

	var b strings.Builder
	b.WriteString("curl -X ")
	b.WriteString(method)
	b.WriteString(" '")
	b.WriteString(url)
	b.WriteString("'")
	for _, h := range headers {
		name, value := h[0], h[1]
		if strings.EqualFold(name, "host") {
			continue
		}
		b.WriteString(" \\\n  -H '")
		b.WriteString(name)
		b.WriteString(": ")
		b.WriteString(value)
		b.WriteString("'")
	}
	if len(body) > 0 {
		b.WriteString(" \\\n  --data-binary '")
		b.WriteString(string(body))
		b.WriteString("'")
	}
	return b.String()
}

// Raw renders the request and response bytes separated by a blank line.
func Raw(ex *store.Exchange) string {
	return string(ex.ReqRaw) + "\n\n" + string(ex.RespRaw)
}

type harLog struct {
	Log harLogBody `json:"log"`
}
type harLogBody struct {
	Version string     `json:"version"`
	Creator harCreator `json:"creator"`
	Entries []harEntry `json:"entries"`
}
type harCreator struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}
type harEntry struct {
	StartedDateTime string        `json:"startedDateTime"`
	Time            float64       `json:"time"`
	Request         harRequest    `json:"request"`
	Response        harResponse   `json:"response"`
	Cache           struct{}      `json:"cache"`
	Timings         harTimings    `json:"timings"`
	ServerIPAddress string        `json:"serverIPAddress,omitempty"`
}
type harTimings struct {
	Send float64 `json:"send"`
	Wait float64 `json:"wait"`
	Receive float64 `json:"receive"`
}
type harRequest struct {
	Method      string      `json:"method"`
	URL         string      `json:"url"`
	HTTPVersion string      `json:"httpVersion"`
	Cookies     []harCookie `json:"cookies"`
	Headers     []harNameValue `json:"headers"`
	QueryString []harNameValue `json:"queryString"`
	PostData    *harPostData `json:"postData,omitempty"`
	HeadersSize int64       `json:"headersSize"`
	BodySize    int64       `json:"bodySize"`
}
type harResponse struct {
	Status      int            `json:"status"`
	StatusText  string         `json:"statusText"`
	HTTPVersion string         `json:"httpVersion"`
	Cookies     []harCookie    `json:"cookies"`
	Headers     []harNameValue `json:"headers"`
	Content     harContent     `json:"content"`
	RedirectURL string         `json:"redirectURL"`
	HeadersSize int64          `json:"headersSize"`
	BodySize    int64          `json:"bodySize"`
}
type harContent struct {
	Size     int64  `json:"size"`
	MimeType string `json:"mimeType"`
	Text     string `json:"text,omitempty"`
}
type harPostData struct {
	MimeType string `json:"mimeType"`
	Text     string `json:"text"`
}
type harCookie struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}
type harNameValue struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// HAR renders exchanges as a HAR 1.2 archive.
func HAR(exs []*store.Exchange) string {
	log := harLog{Log: harLogBody{
		Version: "1.2",
		Creator: harCreator{Name: "Lantern", Version: "0.1.0"},
		Entries: []harEntry{},
	}}
	for _, ex := range exs {
		if ex == nil {
			continue
		}
		method, target, proto, headers, body := parseRequest(ex.ReqRaw)
		scheme := "http"
		if ex.Meta.TLS {
			scheme = "https"
		}
		url := fmt.Sprintf("%s://%s%s", scheme, ex.Meta.Host, target)
		status, statusText, respHeaders, respBody := parseResponse(ex.RespRaw)
		e := harEntry{
			Time: float64(ex.Meta.RoundtripMs),
			Request: harRequest{
				Method: method, URL: url, HTTPVersion: proto,
				Cookies: []harCookie{}, Headers: toNameValues(headers),
				QueryString: []harNameValue{},
				HeadersSize: int64(len(ex.ReqRaw)), BodySize: int64(len(body)),
			},
			Response: harResponse{
				Status: status, StatusText: statusText, HTTPVersion: proto,
				Cookies: []harCookie{}, Headers: toNameValues(respHeaders),
				Content:     harContent{Size: int64(len(respBody)), MimeType: mimeOf(respHeaders), Text: string(respBody)},
				RedirectURL: "",
				HeadersSize: int64(len(ex.RespRaw)), BodySize: int64(len(respBody)),
			},
			Timings: harTimings{Wait: float64(ex.Meta.RoundtripMs)},
		}
		if len(body) > 0 {
			e.Request.PostData = &harPostData{MimeType: mimeOf(headers), Text: string(body)}
		}
		log.Log.Entries = append(log.Log.Entries, e)
	}
	out, _ := json.MarshalIndent(log, "", "  ")
	return string(out)
}

// Markdown renders findings (with their exchanges) as a report.
func Markdown(findings []store.Finding, exs map[int64]*store.Exchange) string {
	var b strings.Builder
	b.WriteString("# Lantern Report\n\n")
	if len(findings) == 0 {
		b.WriteString("_No findings._\n")
		return b.String()
	}
	for _, f := range findings {
		b.WriteString("## ")
		b.WriteString(f.Title)
		b.WriteString("\n\n")
		b.WriteString(fmt.Sprintf("- **Severity:** %s\n", f.Severity))
		b.WriteString(fmt.Sprintf("- **Request:** #%d\n", f.RequestID))
		if f.Reporter != "" {
			b.WriteString(fmt.Sprintf("- **Reporter:** %s\n", f.Reporter))
		}
		b.WriteString("\n")
		if f.Description != "" {
			b.WriteString(f.Description)
			b.WriteString("\n\n")
		}
		if ex := exs[f.RequestID]; ex != nil {
			b.WriteString("### Request\n\n```http\n")
			b.Write(ex.ReqRaw)
			b.WriteString("\n```\n\n### Response\n\n```http\n")
			b.Write(ex.RespRaw)
			b.WriteString("\n```\n\n")
		}
	}
	return b.String()
}

func defaultPort(scheme string, port int) bool {
	return (scheme == "http" && port == 80) || (scheme == "https" && port == 443)
}

func parseRequest(raw []byte) (method, target, proto string, headers [][2]string, body []byte) {
	idx := bytes.Index(raw, []byte("\r\n\r\n"))
	head := raw
	if idx >= 0 {
		head = raw[:idx]
		body = raw[idx+4:]
	}
	lines := bytes.Split(head, []byte("\r\n"))
	if len(lines) > 0 {
		parts := strings.SplitN(string(lines[0]), " ", 3)
		if len(parts) == 3 {
			method, target, proto = parts[0], parts[1], parts[2]
		}
	}
	for _, ln := range lines[1:] {
		if i := bytes.IndexByte(ln, ':'); i >= 0 {
			headers = append(headers, [2]string{string(ln[:i]), strings.TrimSpace(string(ln[i+1:]))})
		}
	}
	return
}

func parseResponse(raw []byte) (status int, statusText string, headers [][2]string, body []byte) {
	idx := bytes.Index(raw, []byte("\r\n\r\n"))
	head := raw
	if idx >= 0 {
		head = raw[:idx]
		body = raw[idx+4:]
	}
	lines := bytes.Split(head, []byte("\r\n"))
	if len(lines) > 0 {
		parts := strings.SplitN(string(lines[0]), " ", 3)
		if len(parts) >= 2 {
			fmt.Sscanf(parts[1], "%d", &status)
			if len(parts) == 3 {
				statusText = parts[2]
			}
		}
	}
	for _, ln := range lines[1:] {
		if i := bytes.IndexByte(ln, ':'); i >= 0 {
			headers = append(headers, [2]string{string(ln[:i]), strings.TrimSpace(string(ln[i+1:]))})
		}
	}
	return
}

func toNameValues(h [][2]string) []harNameValue {
	out := make([]harNameValue, 0, len(h))
	for _, p := range h {
		out = append(out, harNameValue{Name: p[0], Value: p[1]})
	}
	return out
}

func mimeOf(headers [][2]string) string {
	for _, h := range headers {
		if strings.EqualFold(h[0], "content-type") {
			return h[1]
		}
	}
	return ""
}