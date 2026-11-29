package main

import (
	"github.com/pallab-js/lantern/internal/core"
	"github.com/pallab-js/lantern/internal/core/store"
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