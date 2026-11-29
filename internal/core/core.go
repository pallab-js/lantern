// Package core is Lantern's engine: a plain Go library with no Wails imports.
//
// The desktop (app.go) and any future headless server are thin adapters over
// this package. Keeping the core Wails-free keeps it unit-testable and lets the
// same React UI run in a browser via a server build.
package core

// Version is the semantic version of the Lantern core.
const Version = "0.1.0"

// Core is the top-level engine handle. Concrete subsystems (proxy, store,
// httpql, ...) are attached here as they are implemented in later phases.
type Core struct {
	// subsystems are wired in Phase 1+ (proxy, store, httpql, ...).
}

// New constructs a Core. It performs no I/O yet; later phases open the proxy
// listener and the per-project SQLite store here.
func New() *Core {
	return &Core{}
}

// Ping is a trivial round-trip used to verify the binding/event plumbing.
func (c *Core) Ping() string {
	return "pong"
}