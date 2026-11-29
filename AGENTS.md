# Project rules

- Go core in `internal/core` has **NO** Wails imports. `app.go` / services are
  adapters only.
- All HTTP bytes are raw (`[]byte`). Never use `http.Client` for Replay/Automate;
  use `rawhttp`.
- SQLite via `modernc.org/sqlite`. All SQL parameterized. Numbered migrations in
  `internal/core/store/migrations`.
- Every package ships table-driven tests. Parsers get a fuzz test.
- Frontend: React + TS strict, Tailwind only (no CSS files except tokens),
  TanStack Query for data, Zustand for UI state.
- Never load unbounded rows into memory or the DOM. Cursor pagination +
  virtualization.
- Proxy binds `127.0.0.1` by default. Private keys `0600`. No telemetry. No
  network calls except the user's traffic.
- Small commits. After each task run:
  `go vet . ./internal/... && go test . ./internal/... && pnpm -C frontend typecheck && pnpm -C frontend test`
  (or `make check`).
- Wails v3 only. Regenerate bindings with `wails3 generate bindings` after
  service changes.

## Working loop per task

1. Write a short plan + test list first.
2. Write/approve tests before the engine (HTTPQL, rawhttp, rules especially).
3. Run, then dogfood: point a browser at the proxy and use it for a real session.
4. Commit; update `docs/ARCHITECTURE.md` with any decision that changed.