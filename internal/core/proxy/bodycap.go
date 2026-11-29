package proxy

import (
	"bytes"
	"strconv"
	"strings"
)

// capStoredRaw truncates the body of a raw HTTP message for storage only; the
// bytes sent to the client/origin are never modified. An existing
// Content-Length header is rewritten so stored messages stay self-consistent.
func capStoredRaw(raw []byte, max int64) []byte {
	if max <= 0 || int64(len(raw)) <= max {
		return raw
	}
	sepAt := bytes.Index(raw, []byte("\r\n\r\n"))
	sepLen := 4
	if sepAt < 0 {
		sepAt = bytes.Index(raw, []byte("\n\n"))
		sepLen = 2
	}
	if sepAt < 0 {
		return raw // no body to truncate safely
	}
	bodyStart := sepAt + sepLen
	if len(raw)-bodyStart <= int(max) {
		return raw
	}
	header := rewriteContentLength(raw[:bodyStart], int(max))
	out := make([]byte, 0, len(header)+int(max))
	out = append(out, header...)
	out = append(out, raw[bodyStart:bodyStart+int(max)]...)
	return out
}

func rewriteContentLength(header []byte, n int) []byte {
	lines := bytes.Split(header, []byte("\n"))
	changed := false
	for i, line := range lines {
		crlf := bytes.HasSuffix(line, []byte("\r"))
		bare := bytes.TrimSuffix(line, []byte("\r"))
		name, _, ok := splitHeader(string(bare))
		if !ok || !strings.EqualFold(name, "Content-Length") {
			continue
		}
		replacement := []byte("Content-Length: " + strconv.Itoa(n))
		if crlf {
			replacement = append(replacement, '\r')
		}
		lines[i] = replacement
		changed = true
	}
	if !changed {
		return header
	}
	return bytes.Join(lines, []byte("\n"))
}
