# Lantern — Standalone Open-Source Build Plan (local, executable)

> Implementation-ready plan to build **Lantern**, a local-first, minimal web proxy & request-testing toolkit (an independent, clean-room alternative in the spirit of Caido for **authorized** security testing), as a **free, MIT-licensed, standalone GitHub project**, developed and run **locally** on this machine.
>
> This file customizes and supersedes the working `PLAN.md`. During Phase 0 the implementation agent copies this content into the repo as `PLAN.md` and refines `docs/`.

---

## 0. Resolved decisions (locked)

| Decision | Value |
|---|---|
| Project name | **Lantern** |
| License | **MIT** (see `LICENSE`) |
| Module path | `github.com/<owner>/lantern` (`<owner>` resolved at execution via `gh api user --jq .login`) |
| Wails app ID | `lantern.localhost` |
| Desktop framework | **Wails v3** (v3.0.0+ is stable as of Oct 2026; requires **Go 1.26+**) |
| GitHub | **Create a public repo now** via `gh`, set remote, push initial scaffold |
| Stack | Go (core) + Wails v3 + React + Vite + TypeScript (strict) + Tailwind + SQLite (`modernc.org/sqlite`) |
| Host | macOS on Apple Silicon (this machine). No Docker available → all integration tests run locally via `httptest`/TLS. |

**Non-negotiables carried from the brief:** clean-room (no Caido code/assets/branding), proxy binds `127.0.0.1` by default, private keys `0600`, no telemetry, no network calls except the user's proxied traffic, raw-byte fidelity for replay/automate (never `http.Client`).

---

## 1. Local environment bootstrap (do first, in order)

1. **Verify/upgrade Go to ≥ 1.26** (Wails v3 hard requirement):
   - `go version` → if `< 1.26`, `brew upgrade go` (or `brew install go`).
   - Confirm `go version` reports `go1.26.x` or newer.
2. **Install Wails v3 CLI** (not currently installed):
   - `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0`
   - `wails3 setup` (guided; installs/checks platform deps)
   - `wails3 doctor` (must pass on macOS)
3. **Node/pnpm** already present (Node 24, pnpm). Confirm `pnpm --version`.
4. **GitHub auth**: confirm `gh auth status`; if not logged in, `gh auth login`.
5. **Resolve owner**: `gh api user --jq .login` → use as `<owner>` everywhere below.

> If any step needs an interactive/elevated command the sandbox blocks, the implementation agent runs it in a normal terminal and reports the result.

---

## 2. Repository & GitHub bootstrap

Run from the repo root (`/Users/pallabpc/Desktop/caidalt`):

1. `git init` (already a repo with no commits) and set default branch `main`.
2. Create the public repo and push:
   - `gh repo create lantern --public --source=. --remote=origin --push` (or `gh repo create <owner>/lantern --public ...`).
3. Add OSS scaffolding files (all permissive/independent, no Caido branding):
   - `LICENSE` — MIT, copyright `2026 <owner>`.
   - `README.md` — what it is, status (WIP), build/run instructions, disclaimer ("for authorized testing only"), screenshots placeholder.
   - `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md` (Contributor Covenant), `SECURITY.md` (how to report vulns; CA-key handling note).
   - `.gitignore` — Go (`/bin`, `*.test`), Node (`node_modules`, `dist`), Wails build artifacts (`build/bin`, `frontend/dist`), local data (`*.lantern`, `.lantern/`), OS files.
   - `.golangci.yml` (or rely on `go vet`), `frontend/.prettierrc`, `frontend/eslint` config.
   - `docs/` with `ARCHITECTURE.md`, `HTTPQL.md`, `PLAN.md` (this file).
   - `AGENTS.md` at repo root (rules from §8 below) — commit before generating feature code.
4. Commit initial scaffold; `git push -u origin main`.
5. (Optional) set branch protection on `main` via `gh` if desired.

---

## 3. Architecture (unchanged core decisions)

```
Wails v3 app (webview: React+Vite+TS+Tailwind)
   ▲ Wails v3 Services (method calls)   ▲ Wails v3 Events (live feed)
   │
Go core (internal/core) — NO Wails imports
   proxy ─► rawhttp ─► store(SQLite) ─► httpql ─► query API
     │         ▲            ▲
   intercept   │        rules (match&replace)
   queue    replay / automate engines   scope   findings
```

Key decisions (carry forward):
1. **Core is a plain Go library, zero Wails imports.** `app.go`/services are thin adapters. Enables a later headless HTTP/WS server (Wails v3 supports server builds) so the same React UI runs in a browser.
2. **Wails v3 services model** (not v2 context-bound bindings): register services with the app; exported methods are callable from the frontend; regenerated bindings via `wails3 generate bindings`.
3. **SQLite** via `modernc.org/sqlite` (pure Go, no CGO). WAL, `synchronous=NORMAL`, FTS5. One file per project (`*.lantern`).
4. **Raw-first `rawhttp`**: unit of truth is raw bytes. Proxy parses minimally; replay/automate write bytes to TCP/TLS with a tolerant reader — never `http.Client`. `crypto/tls` for MITM leaf minting; `utls` later.
5. **Custom CONNECT-MITM proxy loop** (~500 lines) for byte control + interception hooks; fall back to `elazarl/goproxy` only if needed.
6. **HTTP/1.1 only in v1** (ALPN `http/1.1` toward client); h2 in v2.
7. **Live feed**: core emits batched "new rows" events (~100 ms / 200 rows); UI never polls.
8. **Large lists**: cursor pagination (`WHERE id < ? ORDER BY id DESC LIMIT 200`) + virtualization; never load all history.

### Libraries
WebSocket `github.com/coder/websocket` · zstd `github.com/klauspost/compress/zstd` · HTTPQL hand-written Pratt parser · JS (v2) `github.com/dop251/goja` · UI TanStack Table+Virtual · Editor CodeMirror 6 (custom HTTP mode) · State Zustand + TanStack Query · Primitives Radix + shadcn-style + Tailwind · Node graph (v2) React Flow · Tests Go `testing`+native fuzz, UI Vitest + Playwright (mocked bindings).

---

## 4. Repository layout

```
lantern/
├─ main.go                  # Wails v3 entrypoint
├─ app.go                   # service registration + event emitters (adapters only)
├─ internal/core/
│  ├─ ca/ proxy/ rawhttp/ intercept/ rules/ scope/ httpql/ store/
│  ├─ replay/ automate/ findings/ export/ workflow/(v2)
├─ frontend/
│  ├─ src/features/{history,intercept,replay,automate,sitemap,findings,rules,scope,settings}/
│  ├─ src/components/  src/lib/
│  └─ vite.config.ts, tailwind config
├─ docs/  (PLAN.md, ARCHITECTURE.md, HTTPQL.md)
├─ AGENTS.md  README.md  LICENSE  CONTRIBUTING.md  CODE_OF_CONDUCT.md  SECURITY.md
└─ .github/workflows/ci.yml
```

---

## 5. Data model (SQLite, one file per project)

Use the schema in the original brief (section 5): `meta`, `requests`, `responses`, `search_idx` (FTS5 trigram, `content=''`), `ws_messages`, `filter_presets`, `scope_rules`, `match_rules`, `replay_collections/sessions/entries`, `automate_sessions/tasks/results`, `findings`. Notes: sitemap is **derived** (not stored); add retention/size setting + "vacuum project" early; store wire bytes, decode gzip/br/deflate only in the viewer. Migrations are numbered files under `store/migrations`.

---

## 6. HTTPQL (compatible-in-spirit query language)

Grammar (AND binds tighter than OR, parentheses, `preset:name|alias`):
```
expr:=or; or:=and ("OR" and)*; and:=atom ("AND" atom)*; atom:="(" expr ")"|clause
clause:= ns "." field op value | "preset:" (name|alias)
ns:= "req"|"resp"; op:= eq|ne|gt|gte|lt|lte|like|nlike|regex|nregex|cont|ncont
```
First fields: `req.host/port/method/path/ext/raw`, `resp.code/raw` (add `req.created_at`, `resp.roundtrip`, `resp.length` later). Compiler: AST → **parameterized SQL** (`host=?`, `LIKE`, `REGEXP` via registered Go func, `raw` via FTS with fallback scan). **Never concatenate user values into SQL.** Deliver typed parse errors with column positions, autocomplete metadata, 100+ table-driven tests + a Go fuzz test ("never panics; always valid SQL or typed error").

---

## 7. Feature specs (definition of done)

- **Proxy & CA**: configurable listen (default `127.0.0.1:8080`); CA generated on first run, key `0600` in app data dir; "Export CA" + built-in `http://lantern.localhost/` download page; CONNECT MITM for HTTPS; pass-through list for pinned apps; upstream proxy option; stream large bodies, cap stored size. Done: popular HTTPS site browses with no hangs, live history, keep-alive works.
- **History**: virtualized table (ID, method, host, path, status, length, time, source, in-scope badge, tags); HTTPQL filter bar + presets + scope toggle; split request/response viewer (Raw/Pretty/Hex/Render); context menu (Send to Replay/Automate/Findings, copy cURL, add to scope, ignore host).
- **Intercept**: Forwarding vs Queuing; separate req/resp toggles; edit raw, Forward/Drop/Forward-all; safety timeout; in-scope-only option.
- **Match & Replace**: ordered, enable/disable, targets per schema, plain/regex with capture groups, scope-only; applied in proxy path before storage (store original+modified, flag in UI); live rule tester.
- **Replay**: sessions in collections, tabs, send with time/size, per-session history, response diff, optional cookie jar, follow-redirects off; raw editor with HTTP highlighting, auto Content-Length fix toggle.
- **Scope & Sitemap**: allow/deny host globs/regex; sitemap tree with counts, click filters History.
- **Findings & Export**: create from any request (title/severity/description); Markdown report with embedded raw req/resp + cURL PoC; HAR export/import.
- **Automate (v1.5)**: `§…§` placeholders; payload sources list/file/range + processors (URL/base64, prefix/suffix); strategies sequential/parallel/matrix; worker pool with concurrency/delay/rate-limit, pause/resume/cancel, resumable; results table with sortable code/length/time, regex grep column, outlier highlighting, send to Replay.
- **WebSocket (v1.5)**: capture frames both directions, messages table, replay a frame.
- **Convert workflows & scripting (v2)**: React Flow node graph (Input, Base64, URL, Hex, Hash, JSON path, Regex, JS goja sandbox no net/fs, If/Else, Output); passive workflows tag/create findings.

---

## 8. Ground rules (`AGENTS.md`, commit first)

```md
# Project rules
- Go core in internal/core has NO wails imports. app.go/services are adapters only.
- All HTTP bytes are raw ([]byte). Never use http.Client for Replay/Automate; use rawhttp.
- SQLite via modernc.org/sqlite. All SQL parameterized. Numbered migrations in store/migrations.
- Every package ships table-driven tests. Parsers get a fuzz test.
- Frontend: React + TS strict, Tailwind only (no CSS except tokens), TanStack Query for data, Zustand for UI state.
- Never load unbounded rows into memory or the DOM. Cursor pagination + virtualization.
- Proxy binds 127.0.0.1 by default. Private keys 0600. No telemetry. No network calls except the user's traffic.
- Small commits. After each task: `go vet ./... && go test ./... && pnpm -C frontend typecheck && pnpm -C frontend test`.
- Wails v3 only. Regenerate bindings with `wails3 generate bindings` after service changes.
```

Per-task loop: (1) short written plan + test list first; (2) tests before engine (HTTPQL, rawhttp, rules); (3) run + dogfood through the proxy; (4) commit; update `docs/ARCHITECTURE.md` on any decision change.

---

## 9. Phase roadmap (ordered; each phase = one or more small commits)

| Phase | Goal | Done when |
|---|---|---|
| 0 | Scaffold + GitHub + CI | `wails3 dev` shows React shell + left rail; a Go service method round-trips; CI green (vet/test/typecheck) |
| 1 | Proxy + CA + History | HTTPS site browses through proxy; rows stream into virtual table |
| 2 | HTTPQL + presets + search | 100+ parser tests pass; filter bar works with errors underlined |
| 3 | Intercept | Hold/edit/forward/drop; response interception; no goroutine leaks |
| 4 | Replay | Raw send w/ malformed-request tests passing; collections; diff |
| 5 | Match & Replace + Scope | Rules fire live; scope toggle filters History |
| 6 | Sitemap + Findings + Export | cURL/HAR/Markdown export; **MVP release** (macOS build) |
| 7 | Automate | 10k requests w/ pause/resume; outlier highlighting |
| 8 | WebSocket | Frames captured and replayable |
| 9 | Convert + goja scripting | Node graph runs conversions; passive workflow tags traffic |
| 10 | Polish & v2 | Packaging/signing, HTTP/2, headless (server build), plugin API draft |

**Phase 0 prompt:** Scaffold a Wails v3 app (React+Vite+TS strict+Tailwind). Create the §4 layout with empty packages + README/LICENSE/etc. Add a `Ping` service method calling `internal/core`, dark-theme shell with the 8-section left rail. Add `.github/workflows/ci.yml` running `go vet`, `go test`, `pnpm typecheck`, `pnpm test`. Copy this plan into `docs/PLAN.md`. No features yet.

**Phase 1 prompt:** Implement `internal/core/ca` (RSA/ECDSA CA, per-host leaf minting with SANs, mem+disk cache) and `internal/core/proxy` (HTTP proxy, CONNECT TLS MITM, keep-alive, streaming, hop-by-hop handling, upstream proxy). Persist via `store` (§5 schema) and emit batched traffic events. Frontend: History table (TanStack Table+Virtual, cursor pagination) + request/response split viewer (Raw tab). Integration tests with `httptest`/TLS and an in-process client through the proxy.

**Phase 2 prompt:** Implement `internal/core/httpql` (§6): lexer, Pratt parser, AST, SQL compiler (bound params), typed errors w/ positions. 100+ table tests + native fuzz. Preset CRUD in `store`. Frontend: filter bar w/ highlighting, error underline, autocomplete, presets panel.

**Phase 3 prompt:** Intercept hook in proxy: when enabled and exchange matches scope/filter, park in queue awaiting Forward/Drop/Edit; req+resp interception; queue state via events. Frontend: Intercept view, CodeMirror 6 raw editor (custom HTTP mode), queue list, Forward/Drop/Forward-all, mode toggle, timeout. Test concurrency + no goroutine leaks on shutdown.

**Phase 4 prompt:** `rawhttp.Send(ctx,target,rawRequest,opts)` writes raw bytes over TCP/TLS, returns raw response + timing via tolerant reader (chunked/content-length/close-delimited/bad headers); optional auto Content-Length repair. Replay sessions/collections in `store`+`replay`. Frontend: tabs, editor, send, response viewer, per-session history, diff. Tests: duplicate headers, bare-LF, absolute-form targets, oversized bodies.

**Phase 5 prompt:** `rules` (ordered match&replace on req/resp sections, plain+regex w/ groups) and `scope` (allow/deny globs); apply in proxy path, record if modified. Frontend: Rules view (drag-reorder, toggles, live tester), Scope view, scope toggle in History. Tests: ordering, regex groups, Content-Length recalculation after body edits.

**Phase 6 prompt:** Derived sitemap tree (query-driven), Findings CRUD, exporters (cURL, HAR export/import, raw, Markdown report w/ embedded req/resp). Frontend: sitemap filters History on click, Findings table+editor, export menu. Cut an MVP macOS build.

**Phase 7 prompt:** `automate`: parse `§…§`, payload sources (list/file/range)+processors, strategies (sequential/parallel/matrix), worker pool (concurrency/delay/rate-limit), pause/resume/cancel, persisted results, progress via events. Frontend: template editor w/ placeholder insert, payload config, results table w/ outlier highlight + regex grep. Test cancellation, backpressure, results survive restart.

---

## 10. Testing & validation

- **Golden tests** for raw HTTP edge cases (`internal/core/rawhttp/testdata`).
- **Fuzz**: HTTPQL parser, rawhttp reader, match/replace regex.
- **Integration**: local `httptest`/TLS servers, real proxy, assert DB contents (no Docker needed).
- **Perf budgets**: 100k rows @ 60 fps scroll; idle < 250 MB; filter on 100k < 150 ms; cold start < 2 s.
- **UI**: Playwright against Vite dev server with mocked binding client.
- **Definition of done for the whole build**: `go vet ./... && go test ./...`, `pnpm -C frontend typecheck && pnpm -C frontend test`, `wails3 build` succeeds on macOS, and a manual dogfood session (browse → search → replay → report) works end to end.

---

## 11. Risks & mitigations

| Risk | Mitigation |
|---|---|
| Go `net/http` normalizes requests | Raw-first `rawhttp` from day one. |
| HTTP/2/3 traffic | v1 forces `http/1.1` via ALPN; h2 in v2. |
| Cert pinning | Pass-through host list; Frida/etc out of scope. |
| UI jank on huge histories | Cursor pagination, virtualization, batched events, retention. |
| Webview differences | Test macOS now; avoid bleeding-edge CSS/JS; CodeMirror 6. |
| CA key theft | `0600`, per-install unique CA, docs warning; keychain option later. |
| Scope creep to full Burp clone | Hold non-goals; every feature serves capture→search→replay→fuzz→report. |
| Licensing/IP | Clean-room from public docs; own branding; check every dependency license. |
| Wails v3 churn | Pin exact CLI/runtime versions; regenerate bindings deliberately. |
| Go < 1.26 on host | Phase 0 upgrades Go before any Wails work. |

---

## 12. First-week checklist

- [ ] Go ≥ 1.26 verified/upgraded; `wails3 setup` + `wails3 doctor` pass.
- [ ] Public GitHub repo created, initial scaffold pushed, MIT `LICENSE` committed.
- [ ] `AGENTS.md` committed before feature code.
- [ ] Phase 0 scaffold + CI green.
- [ ] Phase 1: one HTTPS page flowing into History end to end.

---

## 13. Sources (clean-room reference only)

- Caido docs index: https://docs.caido.io/llms.txt
- HTTPQL: https://docs.caido.io/concepts/httpql.html
- Filters: https://docs.caido.io/guides/filters
- GraphQL API: https://docs.caido.io/concepts/graphql
- Instances: https://docs.caido.io/concepts/instances
- Burp-to-Caido mapping: https://docs.caido.io/burp-suite/core/tools
- Caido GitHub org: https://github.com/caido
- Beginner's guide (Bugcrowd): https://www.bugcrowd.com/blog/the-ultimate-beginners-guide-to-caido/
- Community Caido MCP server: https://github.com/c0tton-fluff/caido-mcp-server
- Wails v3 docs: https://wails.io  (v3.0.0 released 2026-10-26; requires Go 1.26+)