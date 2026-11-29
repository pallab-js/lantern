// Package core is Lantern's engine: a plain Go library with no Wails imports.
//
// The desktop (app.go) and any future headless server are thin adapters over
// this package. Keeping the core Wails-free keeps it unit-testable and lets the
// same React UI run in a browser via a server build.
package core

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pallab-js/lantern/internal/core/automate"
	"github.com/pallab-js/lantern/internal/core/ca"
	"github.com/pallab-js/lantern/internal/core/export"
	"github.com/pallab-js/lantern/internal/core/httpql"
	"github.com/pallab-js/lantern/internal/core/intercept"
	"github.com/pallab-js/lantern/internal/core/proxy"
	"github.com/pallab-js/lantern/internal/core/replay"
	"github.com/pallab-js/lantern/internal/core/rules"
	"github.com/pallab-js/lantern/internal/core/scope"
	"github.com/pallab-js/lantern/internal/core/settings"
	"github.com/pallab-js/lantern/internal/core/store"
	"github.com/pallab-js/lantern/internal/core/workflow"
	"github.com/pallab-js/lantern/internal/core/ws"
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

// InterceptEvent is emitted when an item is queued or resolved.
type InterceptEvent struct {
	Item     intercept.View `json:"item"`
	Resolved bool           `json:"resolved"`
}

// Core is the top-level engine handle.
type Core struct {
	mu          sync.Mutex
	dataDir     string
	settings    *settings.Store
	store       *store.Store
	ca          *ca.CA
	proxy       *proxy.Proxy
	intercept   *intercept.Queue
	trafficCh   chan TrafficEvent
	interceptCh chan InterceptEvent
	flushDone   chan struct{}

	engMu    sync.RWMutex
	rulesEng *rules.Engine
	scopeEng *scope.Engine
	rulesOn  bool
	scopeOn  bool

	autoMu     sync.Mutex
	autoEng    *automate.Engine
	runners    map[int64]*automate.Runner
	automateCh chan automate.Progress

	passiveMu sync.Mutex
	passive   []passiveWorkflow
}

type passiveWorkflow struct {
	name  string
	graph workflow.Graph
}

// New constructs a Core. It performs no I/O yet.
func New() *Core { return NewWithDataDir(defaultDataDir()) }

// NewWithDataDir constructs a Core rooted at dir. Tests use it to isolate the
// settings file, CA and project database in a temp directory.
func NewWithDataDir(dir string) *Core {
	return &Core{
		dataDir:     dir,
		settings:    settings.New(filepath.Join(dir, "settings.json")),
		trafficCh:   make(chan TrafficEvent, 256),
		interceptCh: make(chan InterceptEvent, 256),
		automateCh:  make(chan automate.Progress, 256),
		rulesOn:     true,
		scopeOn:     true,
		runners:     map[int64]*automate.Runner{},
		autoEng:     &automate.Engine{},
	}
}

// Ping is a trivial round-trip used to verify the binding/event plumbing.
func (c *Core) Ping() string { return "pong" }

// TrafficEvents returns the channel of batched new-exchange events. The UI
// adapter forwards these to the frontend; the core never imports Wails.
func (c *Core) TrafficEvents() <-chan TrafficEvent { return c.trafficCh }

// InterceptEvents returns the channel of intercept queue change events.
func (c *Core) InterceptEvents() <-chan InterceptEvent { return c.interceptCh }

// AutomateEvents returns the channel of automate progress events.
func (c *Core) AutomateEvents() <-chan automate.Progress { return c.automateCh }

// StartProxy opens the project store + CA and starts the proxy listener.
func (c *Core) StartProxy(cfg ProxyConfig) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.proxy != nil {
		return nil // already running
	}
	projectPath := cfg.ProjectPath
	if projectPath == "" {
		projectPath = c.projectPath()
	}
	st, err := store.Open(projectPath)
	if err != nil {
		return err
	}
	caDir := filepath.Join(c.dataDir, "ca")
	authority, err := ca.LoadOrCreate(caDir)
	if err != nil {
		st.Close()
		return err
	}
	c.applyRetention(st)

	c.reloadRulesFrom(st)
	c.reloadScopeFrom(st)
	c.reloadPassiveFrom(st)

	var pending []int64
	var pmu sync.Mutex
	q := intercept.New()
	q.SetChangeHandler(func(v intercept.View, resolved bool) {
		select {
		case c.interceptCh <- InterceptEvent{Item: v, Resolved: resolved}:
		default:
		}
	})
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
		Intercept: func(stage int, meta proxy.InterceptMeta, raw []byte) (int, []byte, bool) {
			st := intercept.Request
			if stage == proxy.InterceptResponse {
				st = intercept.Response
			}
			if !q.Enabled(st) {
				return 0, nil, false
			}
			item := q.Enqueue(st, intercept.Meta{
				Method: meta.Method, Host: meta.Host, Path: meta.Path, Code: meta.Code,
			}, raw)
			action, newRaw, _ := q.Wait(item, 5*time.Minute)
			if action == intercept.Drop {
				return proxy.ActionDrop, nil, true
			}
			return proxy.ActionForward, newRaw, true
		},
		Scope: func(host string) bool {
			c.engMu.RLock()
			e, on := c.scopeEng, c.scopeOn
			c.engMu.RUnlock()
			if !on || e == nil {
				return true
			}
			return e.InScope(host)
		},
		Transform: func(stage int, host string, inScope bool, raw []byte) ([]byte, bool) {
			c.engMu.RLock()
			e, on := c.rulesEng, c.rulesOn
			c.engMu.RUnlock()
			if !on || e == nil || e.Empty() {
				return raw, false
			}
			if stage == proxy.TransformRequest {
				return e.ApplyRequest(raw, inScope)
			}
			return e.ApplyResponse(raw, inScope)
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
	c.intercept = q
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
			c.runPassive(batch)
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
	c.intercept = nil
	if c.store != nil {
		c.store.Close()
		c.store = nil
	}
	return err
}

// InterceptList returns the current intercept queue.
func (c *Core) InterceptList() []intercept.View {
	c.mu.Lock()
	q := c.intercept
	c.mu.Unlock()
	if q == nil {
		return nil
	}
	return q.List()
}

// InterceptForward resolves a queued item as Forward with optional edited bytes.
func (c *Core) InterceptForward(id int64, raw []byte) bool {
	c.mu.Lock()
	q := c.intercept
	c.mu.Unlock()
	if q == nil {
		return false
	}
	return q.Resolve(id, intercept.Forward, raw)
}

// InterceptDrop resolves a queued item as Drop.
func (c *Core) InterceptDrop(id int64) bool {
	c.mu.Lock()
	q := c.intercept
	c.mu.Unlock()
	if q == nil {
		return false
	}
	return q.Resolve(id, intercept.Drop, nil)
}

// InterceptForwardAll resolves every queued item as Forward.
func (c *Core) InterceptForwardAll() {
	c.mu.Lock()
	q := c.intercept
	c.mu.Unlock()
	if q != nil {
		q.ForwardAll()
	}
}

// InterceptSetEnabled toggles request/response interception.
func (c *Core) InterceptSetEnabled(req, resp bool) {
	c.mu.Lock()
	q := c.intercept
	c.mu.Unlock()
	if q != nil {
		q.SetEnabled(req, resp)
	}
}

// ReplaySend sends a raw request and stores the exchange.
func (c *Core) ReplaySend(host, port string, tls bool, raw []byte, autoCL bool, sessionID int64) (*replay.Result, error) {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return nil, os.ErrNotExist
	}
	return replay.Send(context.Background(), st, sessionID, replay.Target{Host: host, Port: port, TLS: tls}, raw, autoCL)
}

// ListSessions returns all replay sessions.
func (c *Core) ListSessions() ([]store.Session, error) {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return nil, nil
	}
	return st.ListSessions()
}

// CreateSession inserts a replay session.
func (c *Core) CreateSession(se store.Session) (int64, error) {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return 0, os.ErrNotExist
	}
	return st.CreateSession(se)
}

// SaveDraft persists a session draft.
func (c *Core) SaveDraft(id int64, draft []byte) error {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return os.ErrNotExist
	}
	return st.SaveDraft(id, draft)
}

// ListEntries returns a session's history request ids.
func (c *Core) ListEntries(sessionID int64) ([]int64, error) {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return nil, nil
	}
	return st.ListEntries(sessionID)
}

// ListCollections returns all replay collections.
func (c *Core) ListCollections() ([]store.Collection, error) {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return nil, nil
	}
	return st.ListCollections()
}

// CreateCollection inserts a replay collection.
func (c *Core) CreateCollection(name string) (int64, error) {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return 0, os.ErrNotExist
	}
	return st.CreateCollection(name)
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

// Search returns a page of history filtered by an HTTPQL expression. An empty
// query returns the unfiltered page. Presets are resolved by name/alias.
func (c *Core) Search(query string, cursor int64, limit int) ([]store.ExchangeMeta, error) {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return nil, nil
	}
	if query == "" {
		return st.QueryHistory(store.HistoryQuery{Cursor: cursor, Limit: limit})
	}
	where, args, err := httpql.Compile(query, st.GetPresetExpr)
	if err != nil {
		return nil, err
	}
	return st.QueryHistory(store.HistoryQuery{Cursor: cursor, Limit: limit, Filter: where, Args: args})
}

// ListPresets returns all saved filter presets.
func (c *Core) ListPresets() ([]store.Preset, error) {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return nil, nil
	}
	return st.ListPresets()
}

// SavePreset creates a filter preset.
func (c *Core) SavePreset(name, alias, expr string) (int64, error) {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return 0, os.ErrNotExist
	}
	return st.InsertPreset(name, alias, expr)
}

// DeletePreset removes a filter preset by id.
func (c *Core) DeletePreset(id int64) error {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return os.ErrNotExist
	}
	return st.DeletePreset(id)
}

// reloadRulesFrom rebuilds the rule engine from the store.
func (c *Core) reloadRulesFrom(st *store.Store) {
	rs, err := st.ListRules()
	if err != nil {
		return
	}
	c.engMu.Lock()
	c.rulesEng = rules.New(rs)
	c.engMu.Unlock()
}

// reloadScopeFrom rebuilds the scope engine from the store.
func (c *Core) reloadScopeFrom(st *store.Store) {
	rs, err := st.ListScope()
	if err != nil {
		return
	}
	c.engMu.Lock()
	c.scopeEng = scope.New(rs)
	c.engMu.Unlock()
}

func (c *Core) reloadRules() {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st != nil {
		c.reloadRulesFrom(st)
	}
}

func (c *Core) reloadScope() {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st != nil {
		c.reloadScopeFrom(st)
	}
}

// ListRules returns all match & replace rules.
func (c *Core) ListRules() ([]store.Rule, error) {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return nil, os.ErrNotExist
	}
	return st.ListRules()
}

// CreateRule inserts a rule and reloads the engine.
func (c *Core) CreateRule(r store.Rule) (int64, error) {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return 0, os.ErrNotExist
	}
	id, err := st.CreateRule(r)
	if err == nil {
		c.reloadRules()
	}
	return id, err
}

// UpdateRule updates a rule and reloads the engine.
func (c *Core) UpdateRule(r store.Rule) error {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return os.ErrNotExist
	}
	if err := st.UpdateRule(r); err != nil {
		return err
	}
	c.reloadRules()
	return nil
}

// DeleteRule removes a rule and reloads the engine.
func (c *Core) DeleteRule(id int64) error {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return os.ErrNotExist
	}
	if err := st.DeleteRule(id); err != nil {
		return err
	}
	c.reloadRules()
	return nil
}

// SetRulesEnabled toggles rule application.
func (c *Core) SetRulesEnabled(on bool) {
	c.engMu.Lock()
	c.rulesOn = on
	c.engMu.Unlock()
}

// ListScope returns all scope rules.
func (c *Core) ListScope() ([]store.ScopeRule, error) {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return nil, os.ErrNotExist
	}
	return st.ListScope()
}

// CreateScope inserts a scope rule and reloads the engine.
func (c *Core) CreateScope(kind, pattern string) (int64, error) {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return 0, os.ErrNotExist
	}
	id, err := st.CreateScope(kind, pattern)
	if err == nil {
		c.reloadScope()
	}
	return id, err
}

// DeleteScope removes a scope rule and reloads the engine.
func (c *Core) DeleteScope(id int64) error {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return os.ErrNotExist
	}
	if err := st.DeleteScope(id); err != nil {
		return err
	}
	c.reloadScope()
	return nil
}

// SetScopeEnabled toggles scope evaluation.
func (c *Core) SetScopeEnabled(on bool) {
	c.engMu.Lock()
	c.scopeOn = on
	c.engMu.Unlock()
}

// TestRules applies the current rule set to raw and reports the result. target
// is "req" or "resp"; inScope controls scopeOnly rules.
func (c *Core) TestRules(target string, raw []byte, inScope bool) (string, bool) {
	c.engMu.RLock()
	e, on := c.rulesEng, c.rulesOn
	c.engMu.RUnlock()
	if !on || e == nil {
		return string(raw), false
	}
	var out []byte
	var changed bool
	if target == "resp" {
		out, changed = e.ApplyResponse(raw, inScope)
	} else {
		out, changed = e.ApplyRequest(raw, inScope)
	}
	return string(out), changed
}

// Sitemap returns host/path aggregates derived from stored traffic.
func (c *Core) Sitemap() ([]store.SitemapNode, error) {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return nil, os.ErrNotExist
	}
	return st.Sitemap()
}

// ListFindings returns all findings.
func (c *Core) ListFindings() ([]store.Finding, error) {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return nil, os.ErrNotExist
	}
	return st.ListFindings()
}

// CreateFinding inserts a finding.
func (c *Core) CreateFinding(f store.Finding) (int64, error) {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return 0, os.ErrNotExist
	}
	if f.CreatedMs == 0 {
		f.CreatedMs = time.Now().UnixMilli()
	}
	return st.CreateFinding(f)
}

// UpdateFinding updates a finding.
func (c *Core) UpdateFinding(f store.Finding) error {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return os.ErrNotExist
	}
	return st.UpdateFinding(f)
}

// DeleteFinding removes a finding.
func (c *Core) DeleteFinding(id int64) error {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return os.ErrNotExist
	}
	return st.DeleteFinding(id)
}

// Export renders exchanges/findings as kind ("curl", "raw", "har", "markdown").
// When ids is empty, all stored exchanges (or all findings for markdown) are
// exported.
func (c *Core) Export(kind string, ids []int64) (string, error) {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return "", os.ErrNotExist
	}
	if kind == "markdown" {
		fs, err := st.ListFindings()
		if err != nil {
			return "", err
		}
		if len(ids) > 0 {
			fs = filterFindings(fs, ids)
		}
		exs := make(map[int64]*store.Exchange, len(fs))
		for _, f := range fs {
			ex, err := st.GetExchange(f.RequestID)
			if err == nil {
				exs[f.RequestID] = ex
			}
		}
		return export.Markdown(fs, exs), nil
	}

	all := len(ids) == 0
	var exs []*store.Exchange
	if all {
		metas, err := st.QueryHistory(store.HistoryQuery{Limit: 200})
		if err != nil {
			return "", err
		}
		for _, m := range metas {
			if ex, err := st.GetExchange(m.ID); err == nil {
				exs = append(exs, ex)
			}
		}
	} else {
		for _, id := range ids {
			if ex, err := st.GetExchange(id); err == nil {
				exs = append(exs, ex)
			}
		}
	}

	switch kind {
	case "curl":
		parts := make([]string, 0, len(exs))
		for _, ex := range exs {
			parts = append(parts, export.Curl(ex))
		}
		return strings.Join(parts, "\n\n"), nil
	case "raw":
		parts := make([]string, 0, len(exs))
		for _, ex := range exs {
			parts = append(parts, export.Raw(ex))
		}
		return strings.Join(parts, "\n\n"), nil
	case "har":
		return export.HAR(exs), nil
	default:
		return "", fmt.Errorf("unknown export kind %q", kind)
	}
}

func filterFindings(fs []store.Finding, ids []int64) []store.Finding {
	want := make(map[int64]bool, len(ids))
	for _, id := range ids {
		want[id] = true
	}
	var out []store.Finding
	for _, f := range fs {
		if want[f.RequestID] || want[f.ID] {
			out = append(out, f)
		}
	}
	return out
}

// StartAutomate launches a fuzzer run and returns its task id.
func (c *Core) StartAutomate(cfg automate.Config) (int64, error) {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return 0, os.ErrNotExist
	}
	r, err := c.autoEng.Start(context.Background(), st, cfg, func(p automate.Progress) {
		select {
		case c.automateCh <- p:
		default:
		}
	})
	if err != nil {
		return 0, err
	}
	c.autoMu.Lock()
	c.runners[r.TaskID()] = r
	c.autoMu.Unlock()
	go func() {
		_ = r.Wait()
		c.autoMu.Lock()
		delete(c.runners, r.TaskID())
		c.autoMu.Unlock()
	}()
	return r.TaskID(), nil
}

func (c *Core) runner(id int64) *automate.Runner {
	c.autoMu.Lock()
	defer c.autoMu.Unlock()
	return c.runners[id]
}

// PauseAutomate pauses a running task.
func (c *Core) PauseAutomate(taskID int64) {
	if r := c.runner(taskID); r != nil {
		r.Pause()
	}
}

// ResumeAutomate resumes a paused task.
func (c *Core) ResumeAutomate(taskID int64) {
	if r := c.runner(taskID); r != nil {
		r.Resume()
	}
}

// CancelAutomate cancels a running task.
func (c *Core) CancelAutomate(taskID int64) {
	if r := c.runner(taskID); r != nil {
		r.Cancel()
	}
}

// ListAutomateSessions returns saved fuzzer sessions.
func (c *Core) ListAutomateSessions() ([]store.AutomateSession, error) {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return nil, os.ErrNotExist
	}
	return st.ListAutomateSessions()
}

// CreateAutomateSession saves a fuzzer session.
func (c *Core) CreateAutomateSession(a store.AutomateSession) (int64, error) {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return 0, os.ErrNotExist
	}
	return st.CreateAutomateSession(a)
}

// ListAutomateResults returns a task's results.
func (c *Core) ListAutomateResults(taskID int64) ([]store.AutomateResult, error) {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return nil, os.ErrNotExist
	}
	return st.ListAutomateResults(taskID)
}

// ListWSMessages returns the captured WebSocket frames for an exchange.
func (c *Core) ListWSMessages(requestID int64) ([]store.WSMessage, error) {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return nil, os.ErrNotExist
	}
	return st.ListWSMessages(requestID)
}

// ReplayWSFrame replays one captured WebSocket frame to the origin over a fresh
// connection.
func (c *Core) ReplayWSFrame(requestID, messageID int64) error {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return os.ErrNotExist
	}
	msgs, err := st.ListWSMessages(requestID)
	if err != nil {
		return err
	}
	var msg *store.WSMessage
	for i := range msgs {
		if msgs[i].ID == messageID {
			msg = &msgs[i]
			break
		}
	}
	if msg == nil {
		return fmt.Errorf("ws message %d not found", messageID)
	}
	ex, err := st.GetExchange(requestID)
	if err != nil {
		return err
	}
	_, err = ws.Replay(context.Background(), ws.Target{
		Host: ex.Meta.Host, Port: strconv.Itoa(ex.Meta.Port), TLS: ex.Meta.TLS,
		Path: ex.Meta.Path,
	}, byte(msg.Opcode), msg.Data)
	return err
}

// reloadPassiveFrom rebuilds the enabled passive workflow list.
func (c *Core) reloadPassiveFrom(st *store.Store) {
	workflows, err := st.ListWorkflows()
	if err != nil {
		return
	}
	var list []passiveWorkflow
	for _, w := range workflows {
		if !w.Enabled || !w.Passive {
			continue
		}
		var g workflow.Graph
		if err := json.Unmarshal([]byte(w.Graph), &g); err != nil {
			continue
		}
		list = append(list, passiveWorkflow{name: w.Name, graph: g})
	}
	c.passiveMu.Lock()
	c.passive = list
	c.passiveMu.Unlock()
}

// runPassive applies passive workflows to freshly stored exchanges, creating a
// finding when a workflow changes the request.
func (c *Core) runPassive(ids []int64) {
	c.passiveMu.Lock()
	list := append([]passiveWorkflow(nil), c.passive...)
	c.passiveMu.Unlock()
	if len(list) == 0 {
		return
	}
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return
	}
	for _, id := range ids {
		ex, err := st.GetExchange(id)
		if err != nil {
			continue
		}
		input := string(ex.ReqRaw)
		for _, pw := range list {
			res, err := workflow.Run(pw.graph, input)
			if err != nil || res.Output == input || strings.TrimSpace(res.Output) == "" {
				continue
			}
			_, _ = st.CreateFinding(store.Finding{
				RequestID: id, Title: pw.name, Description: truncate(res.Output, 500),
				Severity: "info", CreatedMs: time.Now().UnixMilli(),
			})
		}
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// RunWorkflow executes a graph against input.
func (c *Core) RunWorkflow(graphJSON, input string) (*workflow.Result, error) {
	var g workflow.Graph
	if err := json.Unmarshal([]byte(graphJSON), &g); err != nil {
		return nil, err
	}
	return workflow.Run(g, input)
}

// ListWorkflows returns saved workflows.
func (c *Core) ListWorkflows() ([]store.Workflow, error) {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return nil, os.ErrNotExist
	}
	return st.ListWorkflows()
}

// SaveWorkflow inserts a workflow and reloads passive graphs.
func (c *Core) SaveWorkflow(w store.Workflow) (int64, error) {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return 0, os.ErrNotExist
	}
	id, err := st.CreateWorkflow(w)
	if err == nil {
		c.reloadPassiveFrom(st)
	}
	return id, err
}

// UpdateWorkflow updates a workflow and reloads passive graphs.
func (c *Core) UpdateWorkflow(w store.Workflow) error {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return os.ErrNotExist
	}
	if err := st.UpdateWorkflow(w); err != nil {
		return err
	}
	c.reloadPassiveFrom(st)
	return nil
}

// DeleteWorkflow removes a workflow and reloads passive graphs.
func (c *Core) DeleteWorkflow(id int64) error {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st == nil {
		return os.ErrNotExist
	}
	if err := st.DeleteWorkflow(id); err != nil {
		return err
	}
	c.reloadPassiveFrom(st)
	return nil
}

func defaultDataDir() string {
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "lantern")
	}
	return filepath.Join(os.TempDir(), "lantern")
}

func (c *Core) projectPath() string {
	return filepath.Join(c.dataDir, "project.lantern")
}
