// Package core is Lantern's engine: a plain Go library with no Wails imports.
//
// The desktop (app.go) and any future headless server are thin adapters over
// this package. Keeping the core Wails-free keeps it unit-testable and lets the
// same React UI run in a browser via a server build.
package core

import (
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/pallab-js/lantern/internal/core/ca"
	"github.com/pallab-js/lantern/internal/core/proxy"
	"github.com/pallab-js/lantern/internal/core/store"
)

// Version is the semantic version of the Lantern core.
const Version = "0.1.0"

// ProxyConfig configures the proxy listener.
type ProxyConfig struct {
	ListenAddr  string   // default "127.0.0.1:8080"
	Upstream    string   // optional upstream proxy host:port
	MaxBodySize int64    // cap on stored body bytes (0 = unlimited)
	PassThrough []string // host globs to bypass MITM
	ProjectPath string   // optional; default app-data project.lantern
}

// ProxyStatus is the current proxy state reported to the UI.
type ProxyStatus struct {
	Running bool   `json:"running"`
	Addr    string `json:"addr"`
}

// TrafficEvent is a batch of newly stored exchange ids.
type TrafficEvent struct {
	IDs []int64 `json:"ids"`
}

// Core is the top-level engine handle.
type Core struct {
	mu        sync.Mutex
	store     *store.Store
	ca        *ca.CA
	proxy     *proxy.Proxy
	trafficCh chan TrafficEvent
	flushDone chan struct{}
}

// New constructs a Core. It performs no I/O yet.
func New() *Core {
	return &Core{trafficCh: make(chan TrafficEvent, 256)}
}

// Ping is a trivial round-trip used to verify the binding/event plumbing.
func (c *Core) Ping() string { return "pong" }

// TrafficEvents returns the channel of batched new-exchange events. The UI
// adapter forwards these to the frontend; the core never imports Wails.
func (c *Core) TrafficEvents() <-chan TrafficEvent { return c.trafficCh }

// StartProxy opens the project store + CA and starts the proxy listener.
func (c *Core) StartProxy(cfg ProxyConfig) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.proxy != nil {
		return nil // already running
	}
	projectPath := cfg.ProjectPath
	if projectPath == "" {
		projectPath = defaultProjectPath()
	}
	st, err := store.Open(projectPath)
	if err != nil {
		return err
	}
	caDir := filepath.Join(defaultDataDir(), "ca")
	authority, err := ca.LoadOrCreate(caDir)
	if err != nil {
		st.Close()
		return err
	}

	var pending []int64
	var pmu sync.Mutex
	p, err := proxy.New(proxy.Config{
		ListenAddr:  cfg.ListenAddr,
		CA:          authority,
		Store:       st,
		Upstream:    cfg.Upstream,
		MaxBodySize: cfg.MaxBodySize,
		PassThrough: cfg.PassThrough,
		OnExchange: func(m store.ExchangeMeta) {
			pmu.Lock()
			pending = append(pending, m.ID)
			pmu.Unlock()
		},
	})
	if err != nil {
		st.Close()
		return err
	}
	if err := p.Start(); err != nil {
		st.Close()
		return err
	}

	c.store = st
	c.ca = authority
	c.proxy = p
	c.flushDone = make(chan struct{})
	go c.flushLoop(&pmu, &pending)
	return nil
}

func (c *Core) flushLoop(pmu *sync.Mutex, pending *[]int64) {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-c.flushDone:
			return
		case <-ticker.C:
			pmu.Lock()
			if len(*pending) == 0 {
				pmu.Unlock()
				continue
			}
			batch := append([]int64(nil), (*pending)...)
			*pending = (*pending)[:0]
			pmu.Unlock()
			select {
			case c.trafficCh <- TrafficEvent{IDs: batch}:
			default:
			}
		}
	}
}

// StopProxy stops the proxy and closes the store.
func (c *Core) StopProxy() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.proxy == nil {
		return nil
	}
	if c.flushDone != nil {
		close(c.flushDone)
		c.flushDone = nil
	}
	err := c.proxy.Stop()
	c.proxy = nil
	if c.store != nil {
		c.store.Close()
		c.store = nil
	}
	return err
}

// ProxyStatus reports whether the proxy is running and its listen address.
func (c *Core) ProxyStatus() ProxyStatus {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.proxy == nil {
		return ProxyStatus{Running: false}
	}
	addr := ""
	if a := c.proxy.Addr(); a != nil {
		addr = a.String()
	}
	return ProxyStatus{Running: true, Addr: addr}
}

// History returns one cursor-paginated page of exchange metadata.
func (c *Core) History(cursor int64, limit int, host string) ([]store.ExchangeMeta, error) {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return nil, nil
	}
	return st.QueryHistory(store.HistoryQuery{Cursor: cursor, Limit: limit, Host: host})
}

// GetExchange returns a single exchange with raw bytes.
func (c *Core) GetExchange(id int64) (*store.Exchange, error) {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return nil, os.ErrNotExist
	}
	return st.GetExchange(id)
}

func defaultDataDir() string {
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "lantern")
	}
	return filepath.Join(os.TempDir(), "lantern")
}

func defaultProjectPath() string {
	return filepath.Join(defaultDataDir(), "project.lantern")
}