# Lantern

> A local-first, minimal web proxy & request-testing toolkit.

Lantern is a free, open-source, standalone desktop application in the spirit of
Caido: intercept, inspect, replay, and fuzz HTTP(S)/WebSocket traffic for
**authorized** security testing. It runs entirely on your machine — one folder,
no account, no cloud, no telemetry.

> **Status:** early work in progress (Phase 0). Not yet usable. See the roadmap
> in [`docs/PLAN.md`](docs/PLAN.md).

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
wails3 generate bindings      # regenerate TS bindings after Go service changes
wails3 dev                    # run in development mode
wails3 build                  # production build
```

Common developer tasks are wrapped in the `Makefile` (`make check`, `make dev`,
`make build`, ...).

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