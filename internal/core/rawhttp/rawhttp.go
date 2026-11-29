// Package rawhttp is the raw-first HTTP layer: a tolerant parser/framing reader
// and a byte-exact sender used by Replay and Automate. It never uses
// net/http.Client.
package rawhttp

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

// Target is the origin to send to.
type Target struct {
	Host       string
	Port       string
	TLS        bool
	ServerName string // defaults to Host
}

// Options tune a Send.
type Options struct {
	AutoContentLength bool          // insert Content-Length when missing
	Timeout           time.Duration // per-send deadline (0 = none)
}

// Result is the outcome of a Send.
type Result struct {
	RespRaw   []byte
	Roundtrip time.Duration
}

// Send writes rawRequest bytes to target and reads one raw response using a
// tolerant framing reader (chunked, content-length, close-delimited, or bad
// headers). It never uses net/http.Client.
func Send(ctx context.Context, target Target, rawRequest []byte, opts Options) (*Result, error) {
	if opts.AutoContentLength {
		rawRequest = ensureContentLength(rawRequest)
	}
	port := target.Port
	if port == "" {
		if target.TLS {
			port = "443"
		} else {
			port = "80"
		}
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(target.Host, port))
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if target.TLS {
		name := target.ServerName
		if name == "" {
			name = target.Host
		}
		tc := tls.Client(conn, &tls.Config{ServerName: name, NextProtos: []string{"http/1.1"}, InsecureSkipVerify: true})
		if err := tc.HandshakeContext(ctx); err != nil {
			return nil, err
		}
		conn = tc
	}
	if opts.Timeout > 0 {
		_ = conn.SetDeadline(time.Now().Add(opts.Timeout))
	}
	start := time.Now()
	if _, err := conn.Write(rawRequest); err != nil {
		return nil, err
	}
	br := bufio.NewReader(conn)
	resp, err := readResponse(br, methodOf(rawRequest))
	if err != nil {
		return nil, err
	}
	return &Result{RespRaw: resp, Roundtrip: time.Since(start)}, nil
}

// readResponse reads a full HTTP/1.1 response with tolerant framing.
func readResponse(br *bufio.Reader, method string) ([]byte, error) {
	statusLine, err := readLine(br)
	if err != nil {
		return nil, err
	}
	buf := new(bytes.Buffer)
	buf.WriteString(statusLine)
	buf.WriteString("\r\n")

	contentLength := int64(-1)
	chunked := false
	for {
		line, err := readLine(br)
		if err != nil {
			return nil, err
		}
		buf.WriteString(line)
		buf.WriteString("\r\n")
		if line == "" {
			break
		}
		name, value, ok := splitHeader(line)
		if !ok {
			continue
		}
		switch strings.ToLower(name) {
		case "content-length":
			if n, err := strconv.ParseInt(value, 10, 64); err == nil {
				contentLength = n
			}
		case "transfer-encoding":
			if strings.Contains(strings.ToLower(value), "chunked") {
				chunked = true
			}
		}
	}

	code := statusCode(statusLine)
	noBody := method == "HEAD" || code == 204 || code == 304 || (code >= 100 && code < 200)
	switch {
	case noBody:
	case chunked:
		if err := readChunked(br, buf); err != nil {
			return nil, err
		}
	case contentLength >= 0:
		if _, err := io.CopyN(buf, br, contentLength); err != nil {
			return nil, err
		}
	default:
		if _, err := io.Copy(buf, br); err != nil {
			return nil, err
		}
	}
	return buf.Bytes(), nil
}

func readChunked(br *bufio.Reader, out *bytes.Buffer) error {
	for {
		line, err := readLine(br)
		if err != nil {
			return err
		}
		out.WriteString(line)
		out.WriteString("\r\n")
		sizeStr := line
		if i := strings.IndexByte(sizeStr, ';'); i >= 0 {
			sizeStr = sizeStr[:i]
		}
		size, err := strconv.ParseInt(strings.TrimSpace(sizeStr), 16, 64)
		if err != nil {
			return fmt.Errorf("bad chunk size %q: %w", line, err)
		}
		if size == 0 {
			for {
				tl, err := readLine(br)
				if err != nil {
					return err
				}
				out.WriteString(tl)
				out.WriteString("\r\n")
				if tl == "" {
					return nil
				}
			}
		}
		if _, err := io.CopyN(out, br, size); err != nil {
			return err
		}
		if _, err := readLine(br); err != nil {
			return err
		}
		out.WriteString("\r\n")
	}
}

func readLine(br *bufio.Reader) (string, error) {
	line, err := br.ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func splitHeader(line string) (name, value string, ok bool) {
	i := strings.IndexByte(line, ':')
	if i < 0 {
		return "", "", false
	}
	return line[:i], strings.TrimSpace(line[i+1:]), true
}

func statusCode(statusLine string) int {
	parts := strings.SplitN(statusLine, " ", 3)
	if len(parts) < 2 {
		return 0
	}
	code, _ := strconv.Atoi(parts[1])
	return code
}

func methodOf(raw []byte) string {
	line := raw
	if i := bytes.IndexByte(raw, '\n'); i >= 0 {
		line = raw[:i]
	}
	parts := strings.SplitN(strings.TrimRight(string(line), "\r"), " ", 3)
	if len(parts) < 1 {
		return ""
	}
	return parts[0]
}

// ensureContentLength inserts a Content-Length header when the request has a
// body but neither Content-Length nor Transfer-Encoding is present.
func ensureContentLength(raw []byte) []byte {
	idx := bytes.Index(raw, []byte("\r\n\r\n"))
	if idx < 0 {
		return raw
	}
	header := raw[:idx]
	body := raw[idx+4:]
	if len(body) == 0 {
		return raw
	}
	lower := strings.ToLower(string(header))
	if strings.Contains(lower, "content-length:") || strings.Contains(lower, "transfer-encoding:") {
		return raw
	}
	out := make([]byte, 0, len(raw)+32)
	out = append(out, header...)
	out = append(out, []byte("\r\nContent-Length: "+strconv.Itoa(len(body)))...)
	out = append(out, []byte("\r\n\r\n")...)
	out = append(out, body...)
	return out
}