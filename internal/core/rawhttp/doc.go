// Package rawhttp is the raw-first HTTP layer: a tolerant parser/framing reader
// and a byte-exact sender used by Replay and Automate. It never uses
// net/http.Client. Implemented in Phase 4.
package rawhttp