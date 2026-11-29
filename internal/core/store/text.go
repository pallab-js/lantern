package store

import (
	"bytes"
	"unicode/utf8"
)

// maxIndexBody caps how many body bytes are indexed for search.
const maxIndexBody = 64 * 1024

// extractText returns searchable text for a raw HTTP message: the request/status
// line and headers are always included; the body is included only if it looks
// like text (valid UTF-8, no NUL bytes) up to a size cap.
func extractText(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	header := raw
	var body []byte
	if i := bytes.Index(raw, []byte("\r\n\r\n")); i >= 0 {
		header = raw[:i]
		body = raw[i+4:]
	} else if i := bytes.Index(raw, []byte("\n\n")); i >= 0 {
		header = raw[:i]
		body = raw[i+2:]
	}
	var b bytes.Buffer
	b.Write(header)
	if len(body) > 0 && len(body) <= maxIndexBody && looksText(body) {
		b.WriteString("\n")
		b.Write(body)
	}
	return b.String()
}

func looksText(b []byte) bool {
	if bytes.IndexByte(b, 0) >= 0 {
		return false
	}
	return utf8.Valid(b)
}