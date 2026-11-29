// Package proxy implements the HTTP/HTTPS listener: a custom CONNECT-MITM loop
// with byte-level control, interception hooks, keep-alive, streaming and an
// optional upstream proxy. Implemented in Phase 1.
package proxy