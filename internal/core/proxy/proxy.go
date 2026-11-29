// Package proxy implements Lantern's HTTP/HTTPS listener: a custom CONNECT-MITM
// loop with byte-level control, keep-alive, streaming and an optional upstream
// proxy. It persists each exchange through the store and reports new rows via a
// callback. It never uses net/http.Client.
package proxy

import (
	"bufio"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/pallab-js/lantern/internal/core/ca"
	"github.com/pallab-js/lantern/internal/core/store"
)

// Intercept stage and action constants.
const (
	InterceptRequest = iota
	InterceptResponse
)

const (
	ActionForward = iota
	ActionDrop
)

// InterceptMeta describes the exchange being intercepted.
type InterceptMeta struct {
	Method string
	Host   string
	Path   string
	Code   int
}

// InterceptFunc is called for each request/response. Returning intercepted=true
// means the exchange was parked and the returned action applies; newRaw (if
// non-empty) replaces the bytes sent onward. Blocking here blocks the exchange.
type InterceptFunc func(stage int, meta InterceptMeta, raw []byte) (action int, newRaw []byte, intercepted bool)

// Transform stages.
const (
	TransformRequest  = 0
	TransformResponse = 1
)

// ScopeFunc reports whether a host is in scope.
type ScopeFunc func(host string) bool

// TransformFunc rewrites raw bytes for a stage. It returns the (possibly new)
// bytes and whether they changed. inScope is the scope decision for the host.
type TransformFunc func(stage int, host string, inScope bool, raw []byte) (newRaw []byte, modified bool)

// Config configures a Proxy.
type Config struct {
	ListenAddr  string        // default "127.0.0.1:8080"
	CA          *ca.CA        // required for CONNECT MITM
	Store       *store.Store  // required; exchanges are persisted here
	OnExchange  func(store.ExchangeMeta) // called after each stored exchange
	Upstream    string        // optional upstream proxy "host:port"
	MaxBodySize int64         // cap on stored body bytes (0 = unlimited)
	PassThrough []string      // host globs to bypass MITM (pinned apps)
	Intercept   InterceptFunc // optional request/response interception hook
	Scope       ScopeFunc     // optional scope decision (defaults to in-scope)
	Transform   TransformFunc // optional request/response rule rewriting
}

// Proxy is the running proxy server.
type Proxy struct {
	cfg      Config
	ln       net.Listener
	mu       sync.Mutex
	conns    map[net.Conn]struct{}
	closed   bool
	wg       sync.WaitGroup
}

// New validates config and returns a Proxy (not yet listening).
func New(cfg Config) (*Proxy, error) {
	if cfg.ListenAddr == "" {
		cfg.ListenAddr = "127.0.0.1:8080"
	}
	if cfg.CA == nil {
		return nil, fmt.Errorf("proxy: CA is required")
	}
	if cfg.Store == nil {
		return nil, fmt.Errorf("proxy: store is required")
	}
	return &Proxy{cfg: cfg, conns: make(map[net.Conn]struct{})}, nil
}

// Start begins listening and serving in a background goroutine.
func (p *Proxy) Start() error {
	ln, err := net.Listen("tcp", p.cfg.ListenAddr)
	if err != nil {
		return fmt.Errorf("proxy listen %s: %w", p.cfg.ListenAddr, err)
	}
	p.ln = ln
	p.wg.Add(1)
	go p.serve()
	return nil
}

// Addr returns the actual listen address (useful when port is 0).
func (p *Proxy) Addr() net.Addr {
	if p.ln == nil {
		return nil
	}
	return p.ln.Addr()
}

// Stop closes the listener and all active connections, then waits for handlers.
func (p *Proxy) Stop() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	if p.ln != nil {
		_ = p.ln.Close()
	}
	for c := range p.conns {
		_ = c.Close()
	}
	p.mu.Unlock()
	p.wg.Wait()
	return nil
}

func (p *Proxy) serve() {
	defer p.wg.Done()
	for {
		c, err := p.ln.Accept()
		if err != nil {
			p.mu.Lock()
			closed := p.closed
			p.mu.Unlock()
			if closed {
				return
			}
			continue
		}
		p.track(c)
		p.wg.Add(1)
		go func() {
			defer p.wg.Done()
			defer p.untrack(c)
			p.handleConn(c)
		}()
	}
}

func (p *Proxy) track(c net.Conn) {
	p.mu.Lock()
	p.conns[c] = struct{}{}
	p.mu.Unlock()
}

func (p *Proxy) untrack(c net.Conn) {
	p.mu.Lock()
	delete(p.conns, c)
	p.mu.Unlock()
}

// handleConn reads the first request line to decide CONNECT vs plain HTTP.
func (p *Proxy) handleConn(c net.Conn) {
	br := bufio.NewReader(c)
	line, raw, err := readLine(br)
	if err != nil {
		_ = c.Close()
		return
	}
	method, target, proto, ok := parseRequestLine(line)
	if !ok {
		_ = c.Close()
		return
	}
	if method == "CONNECT" {
		p.handleConnect(c, br, target, raw)
		return
	}
	p.handlePlain(c, br, method, target, proto, raw)
}

// handleConnect handles a CONNECT tunnel. With MITM it terminates TLS and serves
// HTTP/1.1 requests; otherwise it pipes bytes to the origin (pass-through).
func (p *Proxy) handleConnect(client net.Conn, br *bufio.Reader, hostport string, firstRaw []byte) {
	// Consume the rest of the CONNECT headers (until blank line).
	if err := discardHeaders(br); err != nil {
		_ = client.Close()
		return
	}
	host, port, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
		port = "443"
	}
	if p.shouldPassThrough(host) {
		// Acknowledge the tunnel, then pipe raw bytes (no MITM).
		if _, err := client.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n")); err != nil {
			_ = client.Close()
			return
		}
		p.passthrough(client, hostport)
		return
	}
	// Acknowledge the tunnel, then MITM.
	if _, err := client.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n")); err != nil {
		_ = client.Close()
		return
	}
	leaf, err := p.cfg.CA.LeafForHost(host)
	if err != nil {
		_ = client.Close()
		return
	}
	tlsConn := tlsServer(client, leaf)
	if err := tlsConn.Handshake(); err != nil {
		_ = client.Close()
		return
	}
	p.serveTLS(tlsConn, host, port)
}

// serveTLS serves HTTP/1.1 requests arriving on a MITM'd TLS connection.
func (p *Proxy) serveTLS(conn net.Conn, defaultHost, defaultPort string) {
	defer conn.Close()
	br := bufio.NewReader(conn)
	for {
		req, err := readRequest(br)
		if err != nil {
			return
		}
		keepAlive := p.exchange(conn, br, req, defaultHost, defaultPort, true)
		if !keepAlive {
			return
		}
	}
}

// handlePlain handles a plain (non-CONNECT) absolute-form HTTP request.
func (p *Proxy) handlePlain(client net.Conn, br *bufio.Reader, method, target, proto string, firstRaw []byte) {
	defer client.Close()
	req, err := readRequestWithFirst(br, firstRaw)
	if err != nil {
		return
	}
	// A single plain request per connection is acceptable for Phase 1.
	p.exchange(client, br, req, "", "80", false)
}

func (p *Proxy) shouldPassThrough(host string) bool {
	for _, g := range p.cfg.PassThrough {
		if matchGlob(g, host) {
			return true
		}
	}
	return false
}

// passthrough pipes raw bytes between client and origin without MITM.
func (p *Proxy) passthrough(client net.Conn, hostport string) {
	origin, err := net.DialTimeout("tcp", hostport, 10*time.Second)
	if err != nil {
		_ = client.Close()
		return
	}
	defer origin.Close()
	done := make(chan struct{}, 2)
	go func() { copyAndClose(origin, client); done <- struct{}{} }()
	go func() { copyAndClose(client, origin); done <- struct{}{} }()
	<-done
	<-done
}