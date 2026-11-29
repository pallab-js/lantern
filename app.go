package main

import (
	"github.com/pallab-js/lantern/internal/core"
)

// App is the Wails service exposed to the frontend. It is a thin adapter: every
// method delegates to internal/core and contains no business logic. Wails
// generates TypeScript bindings from the exported methods of this type.
type App struct {
	core *core.Core
}

// NewApp constructs the App service with a fresh core.
func NewApp() *App {
	return &App{core: core.New()}
}

// Ping verifies the binding round-trip (frontend -> Go -> core -> Go).
func (a *App) Ping() string {
	return a.core.Ping()
}

// Version returns the core version string.
func (a *App) Version() string {
	return core.Version
}