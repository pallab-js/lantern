# Lantern — a local-first, minimal web proxy & request-testing toolkit

> Working title. A lightweight alternative in the spirit of Caido: intercept, inspect, replay, and fuzz HTTP(S)/WebSocket traffic for **authorized** security testing.
> Stack: **Go + Wails + React + Vite + TypeScript + Tailwind CSS + SQLite**.

---

## 0. Read this first: what "reverse engineering Caido" means here

- Caido's core is **not open source**. `github.com/caido/caido` holds releases, the wiki, the roadmap and issues. The engine is a closed-source Rust binary. Open pieces: docs, the JS SDK, the plugin store, the UI kit, and the `convert` crate.
- So this plan is a **black-box, clean-room study** built from public documentation and observable behavior. Do not decompile or copy their binary, assets, or branding. That is also legally safer.
- Behavior and ideas (features, UX flow, a filter-query syntax) are fair game. Pick your own name, logo and UI.
- Use only against systems you are authorized to test. Ship with the proxy bound to `127.0.0.1` and a scope system that warns before sending out-of-scope traffic.

## 1. What Caido does (reverse-engineered feature map)

### Verified from public docs

| Area | Observed behavior |
|---|---|
| Architecture | Client/server split. A **CLI** server handles proxied traffic; a **GUI** client (desktop app or browser) talks to it over **GraphQL** (subscriptions for live data, Bearer-token auth). Same server can run locally, remotely or in Docker. |
| Instance / Projects | An *instance* is a directory holding settings, projects, secrets and plugins. Multiple projects per instance; backups per project. |
| Proxy | Listens on `127.0.0.1:8080` by default. CA certificate is downloaded from `http://caido.localhost/` (browser must use the proxy). Supports invisible proxying for non-proxy-aware clients and an upstream proxy. |
| Intercept | Forwarding vs Queuing mode toggle; requests and responses can be held, edited, forwarded or dropped. HTTP and WebSocket. |
| HTTP History / WS History | Every proxied request/response stored and browsable. WebSocket messages stored too. |
| HTTPQL | Query language over history. Namespaces `req`, `resp`, `preset`. Request fields: `ext`, `host`, `method`, `path`, `port`, `raw` (plus more over time). Response fields: `code`, `raw`. Boolean AND/OR with AND binding tighter, parentheses. |
| Filters | Saved **filter presets** (name + unique alias + HTTPQL expression), scoped per project, selectable from HTTP History/Search. |
| Scope | Include/exclude host rules; scope can be applied as a filter in views. |
| Sitemap | Tree of hosts, paths and requests built from traffic. |
| Match & Replace | Rules that auto-rewrite requests/responses in flight (in Caido's MCP ecosystem these appear as "tamper rules" that can be toggled). |
| Replay | Manual request editor with sessions, collections, history of sends. |
| Automate | Fuzzer: placeholders in a request, payload sources, tasks that can be started/paused/resumed/cancelled, result table. |
| Workflows | Visual node graphs. Kinds: **Passive/Active** (run on traffic or on demand) and **Convert** (data transforms). Nodes include JavaScript, Shell, If/Else and others. |
| Findings | Flag a request as a finding with title, description and reporter; exportable. |
| Traffic sources | Entries are tagged by origin: intercept, replay, automate, import, plugin, workflow, sample. |
| Plugins | Frontend plugins in HTML/CSS/JS via an SDK; backend plugins; community store; custom workflow nodes; custom CSS. |
| Assistant | Paid LLM helper (out of scope for v1). |
| Gaps Caido itself documents | No built-in Collaborator/OOB server, no Sequencer (community plugin), fixed layout, no bundled engagement tools. These are good "don't build" candidates. |

### Inferred from general proxy-tool design (verify while building)

- Automate payload sets are typically: simple list, file/wordlist, numeric range, and processors (encode/prefix/suffix); strategies: sequential, parallel, matrix/all-combinations.
- Raw-byte fidelity matters: security tools must send malformed or odd requests (duplicate headers, bad line endings, smuggling probes) that Go's `net/http` would normalize. This drives a core design decision below.

## 2. Product definition

**Principles:** local-first (one folder, no account, no cloud), minimal (few screens, keyboard-first), practical (the 80% loop: capture → search → replay → fuzz → report), fast on modest hardware.

**v1 scope (MVP):** Proxy + CA, History, HTTPQL + presets, Intercept, Replay, Match & Replace, Scope, Sitemap, Findings, export (cURL, raw, HAR, Markdown report).
**v1.5:** Automate, WebSocket history.
**v2:** Convert workflows, JS scripting (goja), plugins, HTTP/2, headless/remote mode.

**Explicit non-goals for v1:** active vulnerability scanner, collaborator/OOB server, AI assistant, cloud sync, accounts, team features, extension store.

## 3. Architecture

```
┌──────────────────────────── Wails app ────────────────────────────┐
│  React + Vite + TS + Tailwind (webview)                           │
│     ▲  Wails bindings (calls)      ▲  Wails events (live feed)    │
│     │                              │                              │
│  ┌──┴──────────────  Go core (internal/core) ───────────────────┐ │
│  │ proxy ─► rawhttp ─► store(SQLite) ─► httpql ─► query API      │ │
│  │   │         ▲            ▲                                    │ │
│  │ intercept   │         rules (match&replace)                   │ │
│  │ queue    replay / automate engines    scope    findings       │ │
│  └───────────────────────────────────────────────────────────────┘ │
└───────────────────────────────────────────────────────────────────┘
```

Key decisions:

1. **Core is a plain Go library with no Wails imports.** Wails is a thin adapter (bindings + events). This keeps the core testable and lets you add a headless HTTP/WebSocket server later, so the same React UI runs in a browser like Caido's CLI/GUI split.
2. **Wails version:** use Wails v2 (stable) unless v3 has reached a stable release by the time you start; check before scaffolding.
3. **SQLite driver:** `modernc.org/sqlite` (pure Go, no CGO, easy cross-compilation). Enable WAL, `synchronous=NORMAL`, FTS5. One SQLite file per project (`*.lantern`), which makes backup and sharing a file copy.
4. **Raw-first HTTP layer (`rawhttp`):** the unit of truth is raw bytes.
   - Proxy: parse just enough (request line, headers, framing) to forward; keep the original bytes for storage.
   - Replay/Automate: write bytes directly to a TCP/TLS connection and read the response with a tolerant reader. Do **not** go through `http.Client`.
   - Use `crypto/tls` for MITM leaf certs (minted per host from a local CA, cached in memory and on disk). Consider `utls` later for fingerprinting.
5. **Proxy implementation:** start with a small custom CONNECT-MITM loop (about 500 lines) rather than a high-level proxy library, because you need byte-level control and interception hooks. Fall back to `elazarl/goproxy` only if schedule demands.
6. **HTTP/2:** v1 negotiates ALPN `http/1.1` only toward the client, so everything is HTTP/1.1 and raw-editable. Add h2 in v2 (`golang.org/x/net/http2`) with a text rendering of frames.
7. **Live UI feed:** the core emits batched "new rows" events (e.g. every 100 ms or 200 rows). The UI never polls.
8. **Large lists:** the UI asks for pages by cursor (`WHERE id < ? ORDER BY id DESC LIMIT 200`) and virtualizes rows. Never load all history.

### Suggested libraries

| Concern | Choice |
|---|---|
| WebSocket | `github.com/coder/websocket` |
| Compression | `github.com/klauspost/compress/zstd` (store raw bodies compressed) |
| Parser | hand-written Pratt parser for HTTPQL (small grammar, great errors) |
| JS scripting (v2) | `github.com/dop251/goja` |
| UI table | TanStack Table + TanStack Virtual |
| Editor | CodeMirror 6 with a custom HTTP language (Monaco is too heavy) |
| State | Zustand; TanStack Query for Go-binding calls |
| UI primitives | Radix UI + shadcn-style components, Tailwind |
| Node graph (v2) | React Flow |
| Tests | Go: `testing`, native fuzzing; UI: Vitest + Playwright (against the Vite dev server with a mocked binding layer) |

## 4. Repository layout

```
lantern/
├─ main.go                 # wails entrypoint
├─ app.go                  # thin adapters: bindings + event emitters
├─ internal/core/
│  ├─ ca/                  # CA generation, leaf minting, export
│  ├─ proxy/               # listener, CONNECT, MITM, hooks, upstream proxy
│  ├─ rawhttp/             # tolerant parser, raw sender, framing, gzip/br decode view
│  ├─ intercept/           # queue, forward/hold modes, edit & release
│  ├─ rules/               # match & replace engine
│  ├─ scope/               # allow/deny host globs
│  ├─ httpql/              # lexer, parser, AST, SQL compiler
│  ├─ store/               # migrations, DAOs, FTS, retention
│  ├─ replay/              # sessions, collections, sender
│  ├─ automate/            # payloads, strategies, worker pool, results
│  ├─ findings/            # CRUD + report export
│  ├─ export/              # curl, HAR, raw, markdown
│  └─ workflow/            # (v2) convert + scripted nodes
├─ frontend/
│  ├─ src/features/{history,intercept,replay,automate,sitemap,findings,rules,scope,settings}/
│  ├─ src/components/      # table, http-editor, split panes, command palette
│  ├─ src/lib/             # binding client, events, hotkeys
│  └─ vite.config.ts, tailwind.config.ts
├─ docs/                   # PLAN.md, ARCHITECTURE.md, HTTPQL.md
└─ AGENTS.md               # rules for your coding agent (see section 9)
```

## 5. Data model (SQLite, one file per project)

```sql
PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON;

CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT);          -- schema_version, project name

CREATE TABLE requests (
  id          INTEGER PRIMARY KEY,
  source      TEXT NOT NULL,            -- proxy|replay|automate|import|workflow
  tls         INTEGER NOT NULL,
  host        TEXT NOT NULL,
  port        INTEGER NOT NULL,
  method      TEXT NOT NULL,
  path        TEXT NOT NULL,            -- includes query
  ext         TEXT,
  http_ver    TEXT,
  raw         BLOB NOT NULL,            -- zstd(raw request bytes)
  raw_len     INTEGER NOT NULL,
  created_ms  INTEGER NOT NULL,
  in_scope    INTEGER NOT NULL DEFAULT 0,
  origin_id   INTEGER REFERENCES requests(id),   -- e.g. replay derived from
  color       TEXT, note TEXT
);
CREATE INDEX idx_req_host ON requests(host, id);
CREATE INDEX idx_req_created ON requests(created_ms);

CREATE TABLE responses (
  request_id  INTEGER PRIMARY KEY REFERENCES requests(id) ON DELETE CASCADE,
  code        INTEGER,
  raw         BLOB,                     -- zstd(raw response bytes)
  raw_len     INTEGER,
  roundtrip_ms INTEGER,
  created_ms  INTEGER
);
CREATE INDEX idx_resp_code ON responses(code);

-- Searchable text (headers + text bodies up to a size cap; binaries skipped)
CREATE VIRTUAL TABLE search_idx USING fts5(req_text, resp_text, content='', tokenize='trigram');

CREATE TABLE ws_messages (
  id INTEGER PRIMARY KEY, request_id INTEGER REFERENCES requests(id) ON DELETE CASCADE,
  dir TEXT CHECK(dir IN ('c2s','s2c')), opcode INTEGER, data BLOB, created_ms INTEGER
);

CREATE TABLE filter_presets (id INTEGER PRIMARY KEY, name TEXT UNIQUE, alias TEXT UNIQUE, expr TEXT);
CREATE TABLE scope_rules   (id INTEGER PRIMARY KEY, kind TEXT CHECK(kind IN ('allow','deny')), pattern TEXT);
CREATE TABLE match_rules   (id INTEGER PRIMARY KEY, name TEXT, enabled INTEGER, target TEXT, -- req_header|req_body|req_line|resp_header|resp_body|resp_status
                            matcher TEXT, is_regex INTEGER, replacement TEXT, scope_only INTEGER, ord INTEGER);

CREATE TABLE replay_collections (id INTEGER PRIMARY KEY, name TEXT);
CREATE TABLE replay_sessions    (id INTEGER PRIMARY KEY, collection_id INTEGER, name TEXT, host TEXT, port INTEGER, tls INTEGER, draft BLOB);
CREATE TABLE replay_entries     (id INTEGER PRIMARY KEY, session_id INTEGER REFERENCES replay_sessions(id) ON DELETE CASCADE, request_id INTEGER REFERENCES requests(id));

CREATE TABLE automate_sessions (id INTEGER PRIMARY KEY, name TEXT, template BLOB, host TEXT, port INTEGER, tls INTEGER, strategy TEXT, payload_cfg TEXT, concurrency INTEGER, delay_ms INTEGER);
CREATE TABLE automate_tasks    (id INTEGER PRIMARY KEY, session_id INTEGER, state TEXT, started_ms INTEGER, finished_ms INTEGER);
CREATE TABLE automate_results  (id INTEGER PRIMARY KEY, task_id INTEGER, request_id INTEGER, payloads TEXT, code INTEGER, length INTEGER, roundtrip_ms INTEGER, matched INTEGER);

CREATE TABLE findings (id INTEGER PRIMARY KEY, request_id INTEGER REFERENCES requests(id), title TEXT, description TEXT, severity TEXT, reporter TEXT, created_ms INTEGER);
```

Notes:
- **Sitemap is derived**, not stored: group `requests` by host and path segments with a recursive query or an in-memory tree built from a distinct (host, path) scan.
- Add a retention/size setting and a "vacuum project" action early; proxies fill disks.
- Store bodies decoded only for display: keep wire bytes, decode gzip/br/deflate in the viewer.

## 6. HTTPQL-compatible query language

Grammar (compatible in spirit with Caido's documented syntax so users' muscle memory transfers):

```
expr    := or
or      := and ( "OR" and )*
and     := atom ( "AND" atom )*          # AND binds tighter than OR
atom    := "(" expr ")" | clause
clause  := ns "." field op value | "preset:" (name | alias)
ns      := "req" | "resp"
op      := eq | ne | gt | gte | lt | lte | like | nlike | regex | nregex | cont | ncont
value   := "string" | integer
```

Fields to support first: `req.host/port/method/path/ext/raw`, `resp.code/raw`. Add `req.created_at`, `resp.roundtrip`, `resp.length` as you go.

Compiler: AST → parameterized SQL (`host = ?`, `LIKE`, `REGEXP` via a registered Go function, `raw` via the FTS index with a fallback scan). **Never string-concatenate user values into SQL.**
Deliver: precise parse errors with column positions (the UI underlines them), autocomplete metadata (fields/operators per namespace), and a table-driven test file with 100+ cases plus a Go fuzz test that asserts "never panics, always valid SQL or a typed error".

## 7. Feature specs (what "done" means)

**Proxy & CA**
- Listen address/port configurable; default `127.0.0.1:8080`.
- Generate a CA on first run, store the key with `0600` perms in the app data dir, offer "Export CA" and a built-in `http://lantern.localhost/` download page.
- CONNECT MITM for HTTPS; pass-through (no MITM) host list for pinned apps; upstream proxy option.
- Streams large bodies without buffering whole responses; cap stored body size (configurable).
- Acceptance: browse a popular site through it with no hangs, history fills live, keep-alive works.

**History**
- Virtualized table: ID, method, host, path, status, length, time, source, in-scope badge, tags.
- Filter bar with HTTPQL, presets, scope toggle. Split view: request | response with Raw / Pretty / Hex / Render tabs.
- Context menu: Send to Replay, Automate, Findings, copy as cURL, add to scope, ignore host.

**Intercept**
- Modes: Forwarding (pass through) and Queuing (hold). Optional separate toggles for requests and responses.
- Edit raw, Forward / Drop / Forward-all. Queue persists while the UI is open; a safety timeout setting prevents silent hangs.
- Only intercept in-scope traffic option.

**Match & Replace**
- Ordered rules, enable/disable, targets as in the schema, plain or regex with capture groups, optional scope-only. Applied in the proxy path before storage (store both original and modified if rules fired, flagged in the UI).
- Live "test this rule" box against a sample request.

**Replay**
- Sessions in collections, tabs, send button with response time and size, per-session history, diff between two responses, cookie-jar-optional, "follow redirects" off by default.
- Raw editor with HTTP syntax highlighting, auto Content-Length fix toggle.

**Scope & Sitemap**
- Glob/regex host rules (allow/deny). Sitemap tree with counts, click filters History.

**Findings & Export**
- Create from any request; fields title/severity/description; export Markdown report with embedded raw request/response and cURL PoC. Also HAR export/import.

**Automate (v1.5)**
- Mark placeholders in the raw template with `§…§` markers (or a button). Payload sources: list, wordlist file, number range; simple processors (URL/base64 encode, prefix/suffix). Strategies: sequential, parallel (zip), matrix.
- Worker pool with concurrency, per-request delay, global rate limit, pause/resume/cancel, resumable tasks.
- Results table with sortable code/length/time, regex "grep match" column, outlier highlighting (length/status differs from the baseline), send any result to Replay.

**WebSocket (v1.5)** — capture frames both directions, view in a messages table, replay a frame.

**Convert workflows & scripting (v2)** — node graph (React Flow) with nodes: Input, Base64, URL, Hex, Hash, JSON path, Regex, JS (goja sandbox, no network/fs by default), If/Else, Output. Passive workflows run on new traffic and may create findings or tags.

## 8. UX principles (keep it minimal)

- Single window, left rail: **History · Intercept · Replay · Automate · Sitemap · Findings · Rules · Settings**.
- Command palette (`Ctrl/Cmd-K`), vim-ish list navigation, `Ctrl+R` send to Replay, `Ctrl+Enter` send.
- Dark theme first; Tailwind design tokens in CSS variables so a light theme is trivial.
- No modal-heavy flows; side panels and inline editing.
- Show a status bar: proxy up/down, listen address, intercept mode, in-scope count, DB size.

## 9. Vibecoding playbook

### 9.1 Ground rules file (`AGENTS.md` / `CLAUDE.md`)

Put this at the repo root so every session starts aligned:

```md
# Project rules
- Go core in internal/core has NO wails imports. app.go is adapters only.
- All HTTP bytes are raw ([]byte). Never use http.Client for Replay/Automate; use rawhttp.
- SQLite via modernc.org/sqlite. All SQL parameterized. Migrations are numbered files in store/migrations.
- Every new package ships with table-driven tests. Parsers get a fuzz test.
- Frontend: React + TS strict, Tailwind only (no CSS files except tokens), TanStack Query for data, Zustand for UI state.
- Never load unbounded rows into memory or the DOM. Cursor pagination + virtualization.
- Proxy binds 127.0.0.1 by default. Private keys 0600. No telemetry. No network calls except the user's traffic.
- Small commits. After each task: run `go vet ./... && go test ./... && pnpm -C frontend typecheck && pnpm -C frontend test`.
```

### 9.2 Working loop per task

1. Paste the phase prompt below, plus the relevant section of this plan.
2. Ask the agent for a **short written plan + test list first**, then implementation.
3. Write/approve tests before the engine (HTTPQL, rawhttp, rules especially).
4. Run, then dogfood: point your browser at the proxy and use it for a real session.
5. Commit; update `docs/ARCHITECTURE.md` with any decision that changed.

### 9.3 Phase roadmap with prompts

| Phase | Goal | Done when |
|---|---|---|
| 0 | Scaffold | `wails dev` shows a React shell with left rail; Go binding round-trips; CI runs vet/tests/typecheck |
| 1 | Proxy + CA + History | HTTPS site browses through proxy; rows stream into virtual table |
| 2 | HTTPQL + presets + search | 100+ parser tests pass; filter bar works with errors underlined |
| 3 | Intercept | Hold, edit, forward, drop; response interception |
| 4 | Replay | Raw send with malformed-request tests passing; collections |
| 5 | Match & Replace + Scope | Rules fire live; scope toggle filters History |
| 6 | Sitemap + Findings + Export | cURL/HAR/Markdown report export; **MVP release** |
| 7 | Automate | 10k requests run with pause/resume; outlier highlighting |
| 8 | WebSocket | Frames captured and replayable |
| 9 | Convert + goja scripting | Node graph runs conversions; passive workflow tags traffic |
| 10 | Polish & v2 | Packaging/signing, HTTP/2, headless mode, plugin API draft |

**Prompt: Phase 0**
> Scaffold a Wails v2 app with React + Vite + TypeScript (strict) + Tailwind. Create the repo layout from PLAN.md section 4 with empty packages and a README. Add a `Ping` binding in `app.go` that calls `internal/core`, and a dark-theme app shell with a left rail of the 8 sections. Add GitHub Actions running `go vet`, `go test`, `pnpm typecheck`, `pnpm test`. Do not add features yet.

**Prompt: Phase 1**
> Implement `internal/core/ca` (generate RSA/ECDSA CA, mint leaf certs per host with SANs, in-memory + disk cache) and `internal/core/proxy` (HTTP proxy, CONNECT with TLS MITM, keep-alive, streaming, hop-by-hop header handling, upstream proxy option). Persist each exchange through `store` (schema in PLAN.md section 5) and emit batched "traffic" events. Frontend: History table (TanStack Table + Virtual) with cursor pagination and a request/response split viewer (Raw tab only). Include integration tests using `httptest` servers and an in-process client through the proxy.

**Prompt: Phase 2**
> Implement `internal/core/httpql` per PLAN.md section 6: lexer, Pratt parser, AST, SQL compiler with bound parameters, and typed errors with positions. Table-driven tests (100+ cases) and a native Go fuzz test. Add preset CRUD in `store`. Frontend: filter bar with syntax highlighting, error underline, autocomplete for namespaces/fields/operators, and a presets side panel.

**Prompt: Phase 3**
> Implement intercept: a hook in the proxy that, when enabled and the exchange matches scope/filter, parks the exchange in a queue and waits for Forward/Drop/Edit. Support request and response interception. Expose queue state via events. Frontend: Intercept view with a raw editor (CodeMirror 6, custom HTTP mode), queue list, Forward/Drop/Forward-all buttons, mode toggle, and timeout setting. Test with concurrent exchanges and ensure no goroutine leaks on shutdown.

**Prompt: Phase 4**
> Implement `rawhttp.Send(ctx, target, rawRequest, opts)` which writes raw bytes over TCP/TLS and returns raw response bytes with timing, using a tolerant response reader (chunked, content-length, close-delimited, bad headers). Add optional auto Content-Length repair. Implement replay sessions/collections in `store` and `replay`. Frontend: tabs, editor, send button, response viewer, per-session history, and diff view. Tests must cover duplicate headers, bare-LF line endings, absolute-form request targets, and oversized bodies.

**Prompt: Phase 5**
> Implement `rules` (ordered match & replace on request/response sections, plain + regex with capture groups) and `scope` (allow/deny globs). Apply rules in the proxy path and record whether a rule modified an exchange. Frontend: Rules view with drag-reorder, enable toggles, and a live tester; Scope view; scope toggle in History. Add tests for ordering, regex groups, and Content-Length recalculation after body edits.

**Prompt: Phase 6**
> Add derived Sitemap tree (query-driven), Findings CRUD, and exporters (cURL, HAR export/import, raw, Markdown report with embedded request/response). Frontend: Sitemap tree that filters History on click, Findings table + editor, export menu. Cut an MVP build for macOS/Windows/Linux.

**Prompt: Phase 7**
> Implement `automate`: parse `§…§` placeholders, payload sources (list, file, range) with processors, strategies (sequential, parallel, matrix), worker pool with concurrency/delay/rate-limit, pause/resume/cancel, and persisted results. Show progress via events. Frontend: template editor with placeholder insertion, payload config, results table with outlier highlighting and regex grep column. Test cancellation, backpressure, and that results survive an app restart.

### 9.4 Testing strategy

- **Golden tests** for raw HTTP edge cases (store fixtures under `internal/core/rawhttp/testdata`).
- **Fuzz**: HTTPQL parser, rawhttp reader, match/replace regex application.
- **Integration**: spin up `httptest`/TLS servers, run traffic through the real proxy, assert DB contents.
- **Perf budgets**: 100k history rows scroll at 60 fps; idle memory under 250 MB; filter query on 100k rows under 150 ms; cold start under 2 s.
- **UI**: Playwright against Vite dev server with a mocked binding client, so UI work doesn't need the Go side running.

## 10. Risks and mitigations

| Risk | Mitigation |
|---|---|
| Go `net/http` normalizes requests | Raw-first `rawhttp` layer from day one; never route security-relevant sends through `http.Client`. |
| HTTP/2 and HTTP/3 traffic | v1 forces `http/1.1` via ALPN; document it. h2 in v2. |
| Certificate pinning (mobile/desktop apps) | Pass-through host list; document Frida/other approaches as out of scope. |
| UI jank with huge histories | Cursor pagination, virtualization, batched events, retention limits. |
| Webview differences (WebKit on macOS/Linux, WebView2 on Windows) | Test on all three early; avoid bleeding-edge CSS/JS; CodeMirror 6 works everywhere. |
| CA private key theft | `0600` perms, OS keychain option later, per-install unique CA, clear warning in docs. |
| Scope creep toward a full Burp clone | Hold the non-goals list; every new feature must serve the capture → search → replay → fuzz → report loop. |
| Licensing/IP | Clean-room from public docs, own name/branding, don't copy Caido code or assets. Check compatibility of every dependency license. |

## 11. First week checklist

- [ ] Pick the final name and an OSS license (MIT/Apache-2.0 are typical).
- [ ] Decide Wails v2 vs v3 after checking current stability.
- [ ] Phase 0 scaffold and CI green.
- [ ] Start Phase 1 and get one HTTPS page flowing into History end to end, even if ugly.
- [ ] Write `AGENTS.md` from section 9.1 and commit it before generating more code.

## 12. Sources

- Caido docs index: https://docs.caido.io/llms.txt
- HTTPQL: https://docs.caido.io/concepts/httpql.html
- Filters: https://docs.caido.io/guides/filters
- GraphQL API: https://docs.caido.io/concepts/graphql
- Instances: https://docs.caido.io/concepts/instances
- Burp-to-Caido feature mapping: https://docs.caido.io/burp-suite/core/tools
- Caido GitHub org: https://github.com/caido
- Beginner's guide (Bugcrowd): https://www.bugcrowd.com/blog/the-ultimate-beginners-guide-to-caido/
- Community Caido MCP server (shows replay/automate/findings/tamper surface): https://github.com/c0tton-fluff/caido-mcp-server
