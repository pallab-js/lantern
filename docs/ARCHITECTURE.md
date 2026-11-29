# Architecture

Lantern is a local-first desktop app. The engine is a plain Go library; the
desktop shell is a thin Wails v3 adapter; the UI is React.

```
Wails v3 app (webview: React + Vite + TS + Tailwind)
   ▲ Wails v3 Services (method calls)   ▲ Wails v3 Events (live feed)
   │
Go core (internal/core) — NO Wails imports
   proxy ─► rawhttp ─► store(SQLite) ─► httpql ─► query API
     │         ▲            ▲
   intercept   │        rules (match & replace)
   queue    replay / automate engines   scope   findings
```

## Key decisions

1. **Core is Wails-free.** `internal/core` never imports Wails. `app.go` and
   `main.go` are adapters (service registration + event emitters). This keeps the
   core unit-testable and lets a future headless server reuse it (Wails v3
   supports server builds), so the same React UI can run in a browser.
2. **Wails v3 services model.** Services are registered with the app; their
   exported methods are callable from the frontend. Bindings are regenerated with
   `wails3 generate bindings` after any service change.
3. **SQLite** via `modernc.org/sqlite` (pure Go, no CGO). WAL,
   `synchronous=NORMAL`, FTS5. One file per project (`*.lantern`).
4. **Raw-first `rawhttp`.** The unit of truth is raw bytes. The proxy parses
   minimally to forward; Replay/Automate write bytes directly to TCP/TLS with a
   tolerant reader — never `http.Client`.
5. **Custom CONNECT-MITM proxy loop** for byte-level control and interception
   hooks.
6. **HTTP/1.1 only in v1** (ALPN `http/1.1` toward the client); h2 in v2.
7. **Live feed via events.** The core emits batched "new rows" events (~100 ms /
   200 rows). The UI never polls.
8. **Large lists** use cursor pagination + virtualization; never load all
   history.

## Data flow (Phase 1+)

`browser → proxy listener → CONNECT? → TLS MITM (leaf minted by ca) → rawhttp
forward → store(requests/responses) → emit "traffic" event → UI history table`.

## Package map

| Package | Responsibility | Phase |
|---|---|---|
| `ca` | Root CA, per-host leaf minting, cache | 1 |
| `proxy` | Listener, CONNECT, MITM, hooks, upstream | 1 |
| `store` | SQLite, migrations, DAOs, FTS, retention | 1 |
| `httpql` | Lexer, Pratt parser, AST, SQL compiler | 2 |
| `intercept` | Hold/forward/drop queue | 3 |
| `rawhttp` | Tolerant reader, raw sender, framing | 4 |
| `replay` | Sessions, collections, sender | 4 |
| `rules` | Match & replace | 5 |
| `scope` | Allow/deny host globs | 5 |
| `findings` | CRUD + report export | 6 |
| `export` | cURL, HAR, raw, Markdown | 6 |
| `automate` | Fuzzer, payloads, worker pool | 7 |
| `workflow` | Convert/scripted nodes (goja) | 9 (v2) |

## Build & test

- `make check` runs `go vet`, `go test`, frontend typecheck and frontend tests.
- Go commands scope to `. ./internal/...` because the Wails-generated
  `build/ios` and `build/android` main packages only compile under mobile build
  tags.
- Integration tests use local `httptest`/TLS servers through the real proxy (no
  Docker required).