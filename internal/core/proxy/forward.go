package proxy

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/pallab-js/lantern/internal/core/store"
)

// hopByHop headers are connection-scoped and must not be forwarded.
var hopByHop = map[string]bool{
	"connection":          true,
	"keep-alive":          true,
	"proxy-authenticate":  true,
	"proxy-authorization": true,
	"proxy-connection":    true,
	"te":                  true,
	"trailer":             true,
	"upgrade":             true,
}

// exchange forwards one request to the origin, stores the exchange, writes the
// response back to the client, and reports whether the client connection can be
// kept alive for another request.
func (p *Proxy) exchange(client net.Conn, _ *bufio.Reader, req *request, defaultHost, defaultPort string, isTLS bool) bool {
	host, port, useTLS, outTarget := route(req, defaultHost, defaultPort, isTLS)
	if host == "" {
		_ = writeAll(client, []byte("HTTP/1.1 400 Bad Request\r\nContent-Length: 0\r\nConnection: close\r\n\r\n"))
		return false
	}
	outbound := buildOutbound(req, outTarget)

	// Scope + rule rewriting (request).
	inScope := true
	if p.cfg.Scope != nil {
		inScope = p.cfg.Scope(host)
	}
	modified := false
	if p.cfg.Transform != nil {
		if nr, mod := p.cfg.Transform(TransformRequest, host, inScope, outbound); mod {
			outbound = nr
			modified = true
		}
	}

	// Request interception (may block on the UI queue).
	if p.cfg.Intercept != nil {
		action, newRaw, do := p.cfg.Intercept(InterceptRequest, InterceptMeta{
			Method: req.method, Host: host, Path: pathOf(req.target),
		}, req.raw)
		if do {
			if action == ActionDrop {
				return false
			}
			if len(newRaw) > 0 {
				outbound = newRaw
				req.raw = newRaw
			}
		}
	}

	start := time.Now()
	resp, err := p.roundTrip(host, port, useTLS, outbound)
	if err != nil {
		_ = writeAll(client, []byte("HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\nConnection: close\r\n\r\n"))
		return false
	}
	rt := time.Since(start).Milliseconds()

	// Response interception (may block on the UI queue).
	if p.cfg.Intercept != nil {
		action, newRaw, do := p.cfg.Intercept(InterceptResponse, InterceptMeta{
			Method: req.method, Host: host, Path: pathOf(req.target), Code: resp.code,
		}, resp.raw)
		if do {
			if action == ActionDrop {
				return false
			}
			if len(newRaw) > 0 {
				resp.raw = newRaw
			}
		}
	}

	// Response rule rewriting.
	if p.cfg.Transform != nil {
		if nr, mod := p.cfg.Transform(TransformResponse, host, inScope, resp.raw); mod {
			resp.raw = nr
			modified = true
		}
	}

	p.record(req, resp, host, port, useTLS, rt, inScope, modified)

	if err := writeAll(client, resp.raw); err != nil {
		return false
	}
	if resp.closeDelimited || clientWantsClose(req) {
		return false
	}
	return true
}

// route determines the origin host/port/TLS and the origin-form request target.
func route(req *request, defaultHost, defaultPort string, isTLS bool) (host, port string, useTLS bool, outTarget string) {
	outTarget = originForm(req.target)
	if isTLS {
		return defaultHost, defaultPort, true, outTarget
	}
	hp := req.host
	if hp == "" {
		hp = hostFromTarget(req.target)
	}
	host, port = splitHostPortLoose(hp, "80")
	return host, port, false, outTarget
}

// roundTrip dials the origin (optionally over TLS) and performs one request.
func (p *Proxy) roundTrip(host, port string, useTLS bool, outbound []byte) (*response, error) {
	addr := net.JoinHostPort(host, port)
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	conn, err := dialer.Dial("tcp", addr)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if useTLS {
		// Lantern is a testing tool: origin certificates are not verified by
		// default (self-signed internal hosts are common). Verification can be
		// made configurable later.
		tc := tls.Client(conn, &tls.Config{
			ServerName:         host,
			NextProtos:         []string{"http/1.1"},
			InsecureSkipVerify: true,
		})
		if err := tc.Handshake(); err != nil {
			return nil, err
		}
		conn = tc
	}
	if _, err := conn.Write(outbound); err != nil {
		return nil, err
	}
	br := bufio.NewReader(conn)
	return readResponse(br, reqFromOutbound(outbound))
}

// reqFromOutbound builds a minimal request (method/HEAD detection) for response
// framing decisions. The outbound uses the same method as the original.
func reqFromOutbound(outbound []byte) *request {
	line := outbound
	if i := bytes.IndexByte(outbound, '\n'); i >= 0 {
		line = outbound[:i]
	}
	method, _, _, _ := parseRequestLine(strings.TrimRight(string(line), "\r"))
	return &request{method: method}
}

// buildOutbound reconstructs the request in origin-form with hop-by-hop headers
// stripped and Connection: close, preserving the body bytes exactly.
func buildOutbound(req *request, target string) []byte {
	var b bytes.Buffer
	b.WriteString(req.method)
	b.WriteByte(' ')
	b.WriteString(target)
	b.WriteByte(' ')
	b.WriteString(req.proto)
	b.WriteString("\r\n")
	for _, h := range req.headerLines {
		name, _, ok := splitHeader(h)
		if ok && hopByHop[strings.ToLower(name)] {
			continue
		}
		b.WriteString(h)
		b.WriteString("\r\n")
	}
	b.WriteString("Connection: close\r\n\r\n")
	b.Write(req.body)
	return b.Bytes()
}

func (p *Proxy) record(req *request, resp *response, host, port string, useTLS bool, rt int64, inScope, modified bool) {
	now := time.Now().UnixMilli()
	ext := extFromPath(req.target)
	id, err := p.cfg.Store.InsertRequest(store.NewRequest{
		Source: "proxy", TLS: useTLS, Host: host, Port: atoiOr(port, 80),
		Method: req.method, Path: pathOf(req.target), Ext: ext, HTTPVer: req.proto,
		Raw: req.raw, InScope: inScope, Modified: modified, CreatedMs: now,
	})
	if err != nil {
		return
	}
	if err := p.cfg.Store.InsertResponse(store.NewResponse{
		RequestID: id, Code: resp.code, Raw: resp.raw, RoundtripMs: int(rt), CreatedMs: time.Now().UnixMilli(),
	}); err != nil {
		return
	}
	if p.cfg.OnExchange != nil {
		p.cfg.OnExchange(store.ExchangeMeta{
			ID: id, Source: "proxy", TLS: useTLS, Host: host, Port: atoiOr(port, 80),
			Method: req.method, Path: pathOf(req.target), Ext: ext, HTTPVer: req.proto,
			RawLen: len(req.raw), CreatedMs: now, Code: resp.code, RespLen: len(resp.raw),
			RoundtripMs: int(rt),
		})
	}
}

func clientWantsClose(req *request) bool {
	for _, h := range req.headerLines {
		name, value, ok := splitHeader(h)
		if ok && strings.EqualFold(name, "connection") && strings.Contains(strings.ToLower(value), "close") {
			return true
		}
	}
	return false
}

func originForm(target string) string {
	if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") {
		rest := target[strings.Index(target, "://")+3:]
		if i := strings.IndexByte(rest, '/'); i >= 0 {
			return rest[i:]
		}
		return "/"
	}
	return target
}

func pathOf(target string) string {
	p := originForm(target)
	if i := strings.IndexByte(p, '?'); i >= 0 {
		return p[:i] // path without query stored separately? keep full for now
	}
	return p
}

func extFromPath(target string) string {
	p := pathOf(target)
	if i := strings.LastIndexByte(p, '.'); i >= 0 {
		if j := strings.IndexByte(p[i:], '/'); j < 0 {
			return p[i+1:]
		}
	}
	return ""
}

func splitHostPortLoose(hp, defaultPort string) (host, port string) {
	if hp == "" {
		return "", defaultPort
	}
	if h, p, err := net.SplitHostPort(hp); err == nil {
		return h, p
	}
	return hp, defaultPort
}

func atoiOr(s string, def int) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return def
}

func writeAll(c net.Conn, b []byte) error {
	_, err := c.Write(b)
	return err
}