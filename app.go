package main

import (
	"github.com/pallab-js/lantern/internal/core"
	"github.com/pallab-js/lantern/internal/core/automate"
	"github.com/pallab-js/lantern/internal/core/intercept"
	"github.com/pallab-js/lantern/internal/core/replay"
	"github.com/pallab-js/lantern/internal/core/settings"
	"github.com/pallab-js/lantern/internal/core/store"
	"github.com/pallab-js/lantern/internal/core/workflow"
)

// App is the Wails service exposed to the frontend. It is a thin adapter: every
// method delegates to internal/core and contains no business logic. Wails
// generates TypeScript bindings from the exported methods of this type.
type App struct {
	engine *core.Core
}

// NewApp constructs the App service with a fresh core.
func NewApp() *App {
	return &App{engine: core.New()}
}

// core exposes the engine so main can forward traffic events to the frontend.
func (a *App) core() *core.Core { return a.engine }

// Ping verifies the binding round-trip (frontend -> Go -> core -> Go).
func (a *App) Ping() string { return a.engine.Ping() }

// Version returns the core version string.
func (a *App) Version() string { return core.Version }

// GetSettings returns the persisted preferences.
func (a *App) GetSettings() (settings.Settings, error) { return a.engine.Settings() }

// SaveSettings persists preferences and applies listener changes live.
func (a *App) SaveSettings(s settings.Settings) error { return a.engine.SaveSettings(s) }

// ProxyConfig returns the saved listener configuration.
func (a *App) ProxyConfig() (core.ProxyConfig, error) { return a.engine.ProxyConfig() }

// DataDir returns the directory holding settings, CA and project files.
func (a *App) DataDir() string { return a.engine.DataDir() }

// CACertPEM returns the local root CA certificate for export.
func (a *App) CACertPEM() (string, error) { return a.engine.CACertPEM() }

// StorageInfo reports the project database path, size and request count.
func (a *App) StorageInfo() (store.StorageInfo, error) { return a.engine.StorageInfo() }

// PruneHistory applies the saved retention rules to the project database.
func (a *App) PruneHistory() (int64, error) { return a.engine.PruneHistory() }

// Vacuum compacts the project database.
func (a *App) Vacuum() error { return a.engine.Vacuum() }

// StartProxy starts the proxy listener with the given configuration.
func (a *App) StartProxy(cfg core.ProxyConfig) error { return a.engine.StartProxy(cfg) }

// StopProxy stops the proxy listener.
func (a *App) StopProxy() error { return a.engine.StopProxy() }

// ProxyStatus reports the proxy state.
func (a *App) ProxyStatus() core.ProxyStatus { return a.engine.ProxyStatus() }

// History returns a page of exchange metadata (cursor pagination).
func (a *App) History(cursor int64, limit int, host string) ([]store.ExchangeMeta, error) {
	return a.engine.History(cursor, limit, host)
}

// GetExchange returns a single exchange with raw request/response bytes.
func (a *App) GetExchange(id int64) (*store.Exchange, error) {
	return a.engine.GetExchange(id)
}

// Search returns a page of history filtered by an HTTPQL expression.
func (a *App) Search(query string, cursor int64, limit int) ([]store.ExchangeMeta, error) {
	return a.engine.Search(query, cursor, limit)
}

// ListPresets returns all saved filter presets.
func (a *App) ListPresets() ([]store.Preset, error) { return a.engine.ListPresets() }

// SavePreset creates a filter preset.
func (a *App) SavePreset(name, alias, expr string) (int64, error) {
	return a.engine.SavePreset(name, alias, expr)
}

// DeletePreset removes a filter preset by id.
func (a *App) DeletePreset(id int64) error { return a.engine.DeletePreset(id) }

// InterceptList returns the current intercept queue.
func (a *App) InterceptList() []intercept.View { return a.engine.InterceptList() }

// InterceptForward resolves a queued item as Forward with optional edited bytes.
func (a *App) InterceptForward(id int64, raw []byte) bool {
	return a.engine.InterceptForward(id, raw)
}

// InterceptDrop resolves a queued item as Drop.
func (a *App) InterceptDrop(id int64) bool { return a.engine.InterceptDrop(id) }

// InterceptForwardAll resolves every queued item as Forward.
func (a *App) InterceptForwardAll() { a.engine.InterceptForwardAll() }

// InterceptSetEnabled toggles request/response interception.
func (a *App) InterceptSetEnabled(req, resp bool) { a.engine.InterceptSetEnabled(req, resp) }

// ReplaySend sends a raw request and stores the exchange.
func (a *App) ReplaySend(host, port string, tls bool, raw []byte, autoCL bool, sessionID int64) (*replay.Result, error) {
	return a.engine.ReplaySend(host, port, tls, raw, autoCL, sessionID)
}

// ListSessions returns all replay sessions.
func (a *App) ListSessions() ([]store.Session, error) { return a.engine.ListSessions() }

// CreateSession inserts a replay session.
func (a *App) CreateSession(se store.Session) (int64, error) { return a.engine.CreateSession(se) }

// SaveDraft persists a session draft.
func (a *App) SaveDraft(id int64, draft []byte) error { return a.engine.SaveDraft(id, draft) }

// ListEntries returns a session's history request ids.
func (a *App) ListEntries(sessionID int64) ([]int64, error) { return a.engine.ListEntries(sessionID) }

// ListCollections returns all replay collections.
func (a *App) ListCollections() ([]store.Collection, error) { return a.engine.ListCollections() }

// CreateCollection inserts a replay collection.
func (a *App) CreateCollection(name string) (int64, error) { return a.engine.CreateCollection(name) }

// ListRules returns all match & replace rules.
func (a *App) ListRules() ([]store.Rule, error) { return a.engine.ListRules() }

// CreateRule inserts a rule.
func (a *App) CreateRule(r store.Rule) (int64, error) { return a.engine.CreateRule(r) }

// UpdateRule updates a rule.
func (a *App) UpdateRule(r store.Rule) error { return a.engine.UpdateRule(r) }

// DeleteRule removes a rule.
func (a *App) DeleteRule(id int64) error { return a.engine.DeleteRule(id) }

// SetRulesEnabled toggles rule application.
func (a *App) SetRulesEnabled(on bool) { a.engine.SetRulesEnabled(on) }

// ListScope returns all scope rules.
func (a *App) ListScope() ([]store.ScopeRule, error) { return a.engine.ListScope() }

// CreateScope inserts a scope rule.
func (a *App) CreateScope(kind, pattern string) (int64, error) { return a.engine.CreateScope(kind, pattern) }

// DeleteScope removes a scope rule.
func (a *App) DeleteScope(id int64) error { return a.engine.DeleteScope(id) }

// SetScopeEnabled toggles scope evaluation.
func (a *App) SetScopeEnabled(on bool) { a.engine.SetScopeEnabled(on) }

// TestRules applies the current rules to raw and returns the result.
func (a *App) TestRules(target string, raw []byte, inScope bool) (string, bool) {
	return a.engine.TestRules(target, raw, inScope)
}

// Sitemap returns host/path aggregates derived from traffic.
func (a *App) Sitemap() ([]store.SitemapNode, error) { return a.engine.Sitemap() }

// ListFindings returns all findings.
func (a *App) ListFindings() ([]store.Finding, error) { return a.engine.ListFindings() }

// CreateFinding inserts a finding.
func (a *App) CreateFinding(f store.Finding) (int64, error) { return a.engine.CreateFinding(f) }

// UpdateFinding updates a finding.
func (a *App) UpdateFinding(f store.Finding) error { return a.engine.UpdateFinding(f) }

// DeleteFinding removes a finding.
func (a *App) DeleteFinding(id int64) error { return a.engine.DeleteFinding(id) }

// Export renders exchanges/findings as curl, raw, har or markdown.
func (a *App) Export(kind string, ids []int64) (string, error) { return a.engine.Export(kind, ids) }

// AutomateStart launches a fuzzer run and returns its task id.
func (a *App) AutomateStart(cfg automate.Config) (int64, error) { return a.engine.StartAutomate(cfg) }

// AutomatePause pauses a running task.
func (a *App) AutomatePause(taskID int64) { a.engine.PauseAutomate(taskID) }

// AutomateResume resumes a paused task.
func (a *App) AutomateResume(taskID int64) { a.engine.ResumeAutomate(taskID) }

// AutomateCancel cancels a running task.
func (a *App) AutomateCancel(taskID int64) { a.engine.CancelAutomate(taskID) }

// ListAutomateSessions returns saved fuzzer sessions.
func (a *App) ListAutomateSessions() ([]store.AutomateSession, error) {
	return a.engine.ListAutomateSessions()
}

// CreateAutomateSession saves a fuzzer session.
func (a *App) CreateAutomateSession(s store.AutomateSession) (int64, error) {
	return a.engine.CreateAutomateSession(s)
}

// ListAutomateResults returns a task's results.
func (a *App) ListAutomateResults(taskID int64) ([]store.AutomateResult, error) {
	return a.engine.ListAutomateResults(taskID)
}

// ListWSMessages returns the captured WebSocket frames for an exchange.
func (a *App) ListWSMessages(requestID int64) ([]store.WSMessage, error) {
	return a.engine.ListWSMessages(requestID)
}

// ReplayWSFrame replays one captured WebSocket frame.
func (a *App) ReplayWSFrame(requestID, messageID int64) error {
	return a.engine.ReplayWSFrame(requestID, messageID)
}

// RunWorkflow executes a graph against input.
func (a *App) RunWorkflow(graphJSON, input string) (*workflow.Result, error) {
	return a.engine.RunWorkflow(graphJSON, input)
}

// ListWorkflows returns saved workflows.
func (a *App) ListWorkflows() ([]store.Workflow, error) { return a.engine.ListWorkflows() }

// SaveWorkflow inserts a workflow.
func (a *App) SaveWorkflow(w store.Workflow) (int64, error) { return a.engine.SaveWorkflow(w) }

// UpdateWorkflow updates a workflow.
func (a *App) UpdateWorkflow(w store.Workflow) error { return a.engine.UpdateWorkflow(w) }

// DeleteWorkflow removes a workflow.
func (a *App) DeleteWorkflow(id int64) error { return a.engine.DeleteWorkflow(id) }