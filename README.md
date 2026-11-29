# Lantern

> A local-first, minimal web proxy & request-testing toolkit.

Lantern is a free, open-source, standalone desktop application in the spirit of
Caido: intercept, inspect, replay, and fuzz HTTP(S)/WebSocket traffic for
**authorized** security testing. It runs entirely on your machine — one folder,
no account, no cloud, no telemetry.

> **Status:** MVP — phases 0–9 implemented (capture → search → replay → fuzz →
> report). macOS build available; see [`docs/PLAN.md`](docs/PLAN.md) for the
> roadmap and [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) for design notes.

## Features

- **Capture** — CONNECT MITM proxy for HTTP/1.1 and HTTPS, pass-through for
  pinned apps, WebSocket frame capture, live history (virtualized, cursor-paged).
- **Search** — HTTPQL filter bar with saved presets over an FTS5 index.
- **Intercept** — hold, edit, forward or drop requests/responses.
- **Replay** — raw request editor with sessions, collections and history.
- **Automate** — payload sets (list/range/file/matrix), processors, strategies,
  a worker pool with pause/resume/cancel and persisted results.
- **Rules & Scope** — ordered match & replace (plain + regex) and allow/deny host
  globs applied in the proxy path.
- **Sitemap & Findings** — derived host/path tree, findings CRUD, and exports
  (cURL, HAR, raw, Markdown).
- **Convert** — React Flow node graph with base64/URL/hex/hash/JSON/regex/JS
  (goja sandbox) nodes; passive workflows tag traffic as findings.

## ⚠️ Authorized use only

Lantern is a security-testing tool. Use it **only** against systems you own or
are explicitly authorized to test. The proxy binds to `127.0.0.1` by default and
ships a scope system that warns before sending out-of-scope traffic.

## Principles

- **Local-first** — one folder, no account, no cloud.
- **Minimal** — few screens, keyboard-first.
- **Practical** — the 80% loop: capture → search → replay → fuzz → report.
- **Fast** on modest hardware.

## Tech stack

Go (core) + Wails v3 + React + Vite + TypeScript (strict) + Tailwind CSS +
SQLite (`modernc.org/sqlite`, pure Go). The Go core has **no** Wails imports;
`app.go` is a thin adapter, so the same engine can later run headless.

## Building from source

Prerequisites: Go ≥ 1.26, Node 20+ and pnpm, and the Wails v3 CLI:

```sh
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0
wails3 setup
wails3 doctor
```

Then:

```sh
pnpm -C frontend install
wails3 generate bindings      # regenerate bindings after Go service changes
wails3 dev                    # run in development mode
PACKAGE_MANAGER=pnpm wails3 build   # production build (pnpm; default is npm)
```

Common developer tasks are wrapped in the `Makefile` (`make check`, `make dev`,
`make build`, ...). `make check` runs `go vet`, `go test`, frontend typecheck and
frontend tests; `internal/core/integration_test.go` is an end-to-end dogfood test
(browse → search → replay → report).

## Frontend tests

```sh
pnpm -C frontend test          # Vitest unit tests
pnpm -C frontend test:e2e      # Playwright smoke tests (starts Vite dev server)
```

Playwright e2e runs the frontend in browser mode (Wails bindings are mocked), so
it is useful for UI smoke/regression checks but not a replacement for desktop
`wails3 dev` verification.

## Project layout

| Path | Purpose |
|---|---|
| `main.go` | Wails v3 entrypoint (window + service registration) |
| `app.go` | Thin adapter exposing `internal/core` to the frontend |
| `internal/core/` | Engine: `ca`, `proxy`, `rawhttp`, `store`, `httpql`, `intercept`, `rules`, `scope`, `replay`, `automate`, `findings`, `export`, `workflow` |
| `frontend/` | React + Vite + TS + Tailwind UI |
| `docs/` | `PLAN.md`, `ARCHITECTURE.md`, `HTTPQL.md` |
| `AGENTS.md` | Ground rules for coding agents |

## License

[MIT](LICENSE) © 2026 pallab-js.