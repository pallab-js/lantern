# Contributing to Lantern

Thanks for your interest! Lantern is an independent, clean-room project. Please
read the ground rules in [`AGENTS.md`](AGENTS.md) before writing code.

## Getting set up

1. Install Go ≥ 1.26, Node 20+ and pnpm.
2. Install the Wails v3 CLI (`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0`).
3. `pnpm -C frontend install`
4. `wails3 generate bindings`
5. `make check` should pass.

## Ground rules (summary)

- The Go core (`internal/core`) must have **no** Wails imports. `app.go` is an
  adapter only.
- All HTTP bytes are raw (`[]byte`). Never use `http.Client` for Replay/Automate;
  use `rawhttp`.
- SQLite via `modernc.org/sqlite`; all SQL parameterized; numbered migrations in
  `internal/core/store/migrations`.
- Every package ships table-driven tests; parsers get a fuzz test.
- Frontend: React + TS strict, Tailwind only, TanStack Query for data, Zustand
  for UI state. Never load unbounded rows into memory or the DOM.
- No telemetry. No network calls except the user's proxied traffic. Private keys
  are `0600`.

## Pull requests

- Keep commits small and focused.
- Run `make check` before pushing.
- Update `docs/ARCHITECTURE.md` when a decision changes.
- By contributing you agree your contributions are licensed under the
  [MIT license](LICENSE).