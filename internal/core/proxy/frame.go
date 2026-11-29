package proxy

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"strconv"
	"strings"
)

// request is a parsed HTTP/1.1 request with its raw bytes preserved.
type request struct {
	method        string
	target        string
	proto         string
	host          string
	contentLength int64 // -1 when unknown
	chunked       bool
	body          []byte
	headerLines   []string
	raw           []byte
}

// response is a parsed HTTP/1.1 response with its raw bytes preserved.
type response struct {
	code           int
	contentLength  int64
	chunked        bool
	closeDelimited bool
	raw            []byte
	conn           net.Conn     // set for 101 Switching Protocols
	br             *bufio.Reader // buffered reader for the hijacked conn
}

func readLine(br *bufio.Reader) (line string, raw []byte, err error) {
	var buf []byte
	for {
		b, e := br.ReadByte()
		if e != nil {
			return "", buf, e
		}
		buf = append(buf, b)
		if b == '\n' {
			break
		}
	}
	line = strings.TrimSuffix(string(buf), "\n")
	line = strings.TrimSuffix(line, "\r")
	return line, buf, nil
}

func parseRequestLine(line string) (method, target, proto string, ok bool) {
	parts := strings.SplitN(line, " ", 3)
	if len(parts) != 3 {
		return "", "", "", false
	}
	return parts[0], parts[1], parts[2], true
}

// discardHeaders reads header lines up to and including the blank line.
func discardHeaders(br *bufio.Reader) error {
	for {
		line, _, err := readLine(br)
		if err != nil {
			return err
		}
		if line == "" {
			return nil
		}
	}
}

func readRequest(br *bufio.Reader) (*request, error) {
	line, raw, err := readLine(br)
	if err != nil {
		return nil, err
	}
	return readRequestWithFirst(br, raw, line)
}

// readRequestWithFirst reads the headers + body of a request whose request-line
// raw bytes were already consumed (firstRaw). If firstLine is non-empty it is
// used instead of re-parsing.
func readRequestWithFirst(br *bufio.Reader, firstRaw []byte, firstLine ...string) (*request, error) {
	req := &request{contentLength: -1}
	raw := new(bytes.Buffer)
	raw.Write(firstRaw)

	var requestLine string
	if len(firstLine) > 0 && firstLine[0] != "" {
		requestLine = firstLine[0]
	} else {
		requestLine = strings.TrimRight(string(firstRaw), "\r\n")
	}
	req.method, req.target, req.proto, _ = parseRequestLine(requestLine)

	for {
		line, lineRaw, err := readLine(br)
		if err != nil {
			return nil, err
		}
		raw.Write(lineRaw)
		if line == "" {
			break
		}
		req.headerLines = append(req.headerLines, line)
		name, value, found := splitHeader(line)
		if !found {
			continue
		}
		switch strings.ToLower(name) {
		case "host":
			req.host = value
		case "content-length":
			if n, err := strconv.ParseInt(value, 10, 64); err == nil {
				req.contentLength = n
			}
		case "transfer-encoding":
			if strings.Contains(strings.ToLower(value), "chunked") {
				req.chunked = true
			}
		}
	}

	// Determine host from absolute-form target if Host header absent.
	if req.host == "" {
		if h := hostFromTarget(req.target); h != "" {
			req.host = h
		}
	}

	bodyStart := raw.Len()
	switch {
	case req.chunked:
		if err := readChunked(br, raw); err != nil {
			return nil, err
		}
	case req.contentLength > 0:
		if _, err := io.CopyN(raw, br, req.contentLength); err != nil {
			return nil, err
		}
	}
	req.body = append([]byte(nil), raw.Bytes()[bodyStart:]...)
	req.raw = raw.Bytes()
	return req, nil
}

func readResponse(br *bufio.Reader, req *request) (*response, error) {
	statusLine, raw, err := readLine(br)
	if err != nil {
		return nil, err
	}
	resp := &response{contentLength: -1}
	buf := new(bytes.Buffer)
	buf.Write(raw)

	parts := strings.SplitN(statusLine, " ", 3)
	if len(parts) < 2 {
		return nil, fmt.Errorf("bad status line: %q", statusLine)
	}
	resp.code, _ = strconv.Atoi(parts[1])

	for {
		line, lineRaw, err := readLine(br)
		if err != nil {
			return nil, err
		}
		buf.Write(lineRaw)
		if line == "" {
			break
		}
		name, value, found := splitHeader(line)
		if !found {
			continue
		}
		switch strings.ToLower(name) {
		case "content-length":
			if n, err := strconv.ParseInt(value, 10, 64); err == nil {
				resp.contentLength = n
			}
		case "transfer-encoding":
			if strings.Contains(strings.ToLower(value), "chunked") {
				resp.chunked = true
			}
		}
	}

	// Body framing.
	noBody := req.method == "HEAD" || resp.code == 204 || resp.code == 304 || (resp.code >= 100 && resp.code < 200)
	switch {
	case noBody:
		// no body
	case resp.chunked:
		if err := readChunked(br, buf); err != nil {
			return nil, err
		}
	case resp.contentLength >= 0:
		if _, err := io.CopyN(buf, br, resp.contentLength); err != nil {
			return nil, err
		}
	default:
		// Close-delimited: read until EOF.
		resp.closeDelimited = true
		if _, err := io.Copy(buf, br); err != nil {
			return nil, err
		}
	}
	resp.raw = buf.Bytes()
	return resp, nil
}

func readChunked(br *bufio.Reader, out *bytes.Buffer) error {
	for {
		line, lineRaw, err := readLine(br)
		if err != nil {
			return err
		}
		out.Write(lineRaw)
		sizeStr := line
		if i := strings.IndexByte(sizeStr, ';'); i >= 0 {
			sizeStr = sizeStr[:i]
		}
		size, err := strconv.ParseInt(strings.TrimSpace(sizeStr), 16, 64)
		if err != nil {
			return fmt.Errorf("bad chunk size %q: %w", line, err)
		}
		if size == 0 {
			// Consume trailer lines until blank.
			for {
				tl, tRaw, err := readLine(br)
				if err != nil {
					return err
				}
				out.Write(tRaw)
				if tl == "" {
					return nil
				}
			}
		}
		if _, err := io.CopyN(out, br, size); err != nil {
			return err
		}
		// Consume trailing CRLF after chunk data.
		if _, _, err := readLine(br); err != nil {
			return err
		}
	}
}

func splitHeader(line string) (name, value string, ok bool) {
	i := strings.IndexByte(line, ':')
	if i < 0 {
		return "", "", false
	}
	return line[:i], strings.TrimSpace(line[i+1:]), true
}

func hostFromTarget(target string) string {
	if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") {
		rest := target[strings.Index(target, "://")+3:]
		if i := strings.IndexByte(rest, '/'); i >= 0 {
			rest = rest[:i]
		}
		return rest
	}
	return ""
}

func tlsServer(conn net.Conn, cert *tls.Certificate) *tls.Conn {
	return tls.Server(conn, &tls.Config{
		Certificates: []tls.Certificate{*cert},
		NextProtos:   []string{"http/1.1"},
		MinVersion:   tls.VersionTLS12,
	})
}

func copyAndClose(dst, src net.Conn) {
	_, _ = io.Copy(dst, src)
	_ = dst.Close()
}

func matchGlob(pattern, host string) bool {
	if pattern == "" {
		return false
	}
	ok, err := filepath.Match(pattern, host)
	if err != nil {
		return strings.EqualFold(pattern, host)
	}
	return ok
}