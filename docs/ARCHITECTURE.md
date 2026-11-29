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

### Phase 1 implementation notes

- **store**: `modernc.org/sqlite`, WAL + `synchronous=NORMAL`, single connection
  (`SetMaxOpenConns(1)`) to avoid `SQLITE_BUSY`. Numbered migrations embedded
  from `store/migrations`. Raw bodies stored uncompressed for now (zstd is a
  later optimization). History uses cursor pagination (`id < ? ORDER BY id DESC
  LIMIT ?`).
- **ca**: ECDSA P-256 root CA (`ca.crt` 0644, `ca.key` 0600, dir 0700). Per-host
  leaves minted lazily with DNS or IP SANs, cached in memory and on disk
  (`leaves/<sha256>.pem`, 0600).
- **proxy**: custom CONNECT-MITM loop. CONNECT is answered `200`, then TLS is
  terminated with a minted leaf and HTTP/1.1 requests are served. Plain
  (absolute-form) HTTP is forwarded directly. Hop-by-hop headers are stripped and
  `Connection: close` is sent to the origin (one origin connection per request);
  client keep-alive is honored when the response is framed (Content-Length or
  chunked). Pass-through host globs bypass MITM. Origin TLS certificates are not
  verified by default (testing tool; self-signed internal hosts are common).
- **core**: owns store + CA + proxy lifecycle. `StartProxy`/`StopProxy` manage a
  default project at `<UserConfigDir>/lantern/project.lantern` and CA at
  `<UserConfigDir>/lantern/ca`. New exchange ids are batched (100 ms) and emitted
  on a channel; `main.go` forwards them to the frontend as the `traffic` event.
  The core never imports Wails.
- **frontend History**: TanStack Query `useInfiniteQuery` (cursor pages of 200) +
  `@tanstack/react-virtual` rows; a `traffic` event invalidates the query. Split
  view fetches the raw exchange on selection. Proxy auto-starts on mount.

### Phase 3 implementation notes (Intercept)

- **intercept**: `queue.go` holds exchanges at a `Request` or `Response` stage.
  The proxy consults an `InterceptFunc` hook and either forwards, drops, or
  enqueues; `Enqueue`/`Wait`/`Resolve`/`List`/`ForwardAll` manage the queue. A
  5-minute `Wait` timeout prevents a stuck queue from hanging the proxy.
- **core/app**: `interceptCh` feeds `InterceptEvents`; the frontend subscribes to
  the `intercept` event and invalidates the queue query. Methods: `InterceptList`,
  `InterceptForward`, `InterceptDrop`, `InterceptForwardAll`, `InterceptSetEnabled`.

### Phase 4 implementation notes (Replay)

- **rawhttp**: byte-exact sender over TCP/TLS (never `net/http.Client`) with a
  tolerant framing reader (chunked / Content-Length / close-delimited / bad
  headers) and optional auto `Content-Length` repair. Exposes `Send(ctx, Target,
  raw, Options)` returning raw response bytes + roundtrip.
- **replay**: `Send` writes the raw request, stores the exchange with source
  `"replay"`, and optionally links it to a session history entry. Sessions and
  collections are persisted in `store` (`replay.go`). Tests cover status parsing
  and session-entry linkage.
- **core/app**: `ReplaySend` plus `ListSessions`/`CreateSession`/`SaveDraft`/
  `ListEntries`/`ListCollections`/`CreateCollection`. The Replay view provides a
  session sidebar, raw editor, host/port/TLS/auto-CL controls, send, and a
  request/response tabbed viewer with per-session history.

### Phase 5 implementation notes (Rules & Scope)

- **rules**: ordered match & replace over a named section (`req_line`,
  `req_header`, `req_body`, `resp_status`, `resp_header`, `resp_body`). Plain
  strings use `bytes.ReplaceAll`; regex uses `regexp.ReplaceAll` with `$1`/`${1}`
  group expansion. Rules sort by `ord`; `scope_only` rules are skipped when the
  host is out of scope. Rewriting a body recalculates an existing
  `Content-Length` header (chunked/close-delimited bodies are left alone).
- **scope**: ordered allow/deny host globs (`path.Match`, case-insensitive).
  No rules = everything in scope; a matching deny always wins; otherwise a
  matching allow is required when any allow rules exist.
- **proxy**: new `Scope` and `Transform` hooks. Scope is evaluated once per
  exchange; the request transform runs on the origin-form outbound bytes and the
  response transform on the raw response. `record` persists `in_scope` and a new
  `modified` flag (migration `0002`, tracked by a `meta` migration ledger so
  non-idempotent `ALTER TABLE` runs once).
- **core/app**: rule/scope CRUD with engine reload, `SetRulesEnabled`/
  `SetScopeEnabled`, and `TestRules` for the live tester. Frontend: Rules view
  (add/toggle/reorder/delete + live tester), Scope view (allow/deny list), and an
  "in scope only" filter in History.

### Phase 6 implementation notes (Sitemap, Findings, Export, MVP build)

- **store**: `findings` CRUD (`findings.go`) and `Sitemap()` aggregating
  requests by `host, path` with `COUNT(*)` and `GROUP_CONCAT(DISTINCT method)`.
- **export**: pure renderers — `Curl` (runnable command with headers/body),
  `HAR` (valid HAR 1.2 JSON), `Raw` (request+response bytes), `Markdown`
  (findings report with embedded request/response). Tests assert cURL contents,
  HAR JSON validity, and Markdown sections.
- **core/app**: `Sitemap`, findings CRUD, and `Export(kind, ids)` where kind is
  `curl|raw|har|markdown` (empty ids = all). Frontend: Sitemap tree (click a host
  to filter History via `historyHost` in the UI store), Findings table + editor
  (severity cycling), and an Export dropdown in History that downloads the
  rendered text.
- **MVP build**: `wails3 build` (with `PACKAGE_MANAGER=pnpm`) produces
  `bin/lantern` (Mach-O arm64). The build's `generate:bindings` task was aligned
  to emit JS bindings (removed `-ts -clean=true`) so dev and production share one
  binding flavor.

### Phase 7 implementation notes (Automate)

- **template**: `§name§` placeholders; `Placeholders` returns ordered unique
  names, `Render` substitutes values (unknown placeholders left intact).
- **payload**: sources `Values`, `Range` (inclusive), `File` (lines), or `Lists`
  (cartesian product = matrix); processors `identity|base64|urlencode`.
- **engine**: `Start` creates a task, expands cases, and launches a worker pool
  (`sequential` = 1 worker, otherwise `Concurrency`). Each worker renders the
  template, sends via `rawhttp`, stores the exchange (source `automate`) and a
  result row, and reports progress. A `control` (mutex+cond) provides
  pause/resume/cancel; `Wait` finalizes the task as `finished`/`cancelled`.
  Delay/rate-limit is per-request; cancellation is checked between jobs.
- **core/app**: `StartAutomate`/`Pause`/`Resume`/`Cancel`, session + result
  queries, and an `automate` progress event forwarded by `main.go`.
- **frontend**: Automate view with template editor, target/strategy/concurrency/
  delay, payload values + processor, match regex, Start/Pause/Resume/Cancel,
  progress bar, and a results table with outlier highlighting and regex grep.

### Phase 8 implementation notes (WebSocket)

- **ws**: minimal RFC 6455 codec — `ReadFrame` (handles 126/127 extended
  lengths, masking, preserves raw bytes), `WriteFrame` (masking), and `Replay`
  (one-shot handshake + one masked frame + read one frame). Tests cover roundtrip,
  large frames, and handshake replay.
- **proxy**: `roundTrip` keeps the origin connection open on `101 Switching
  Protocols`; `exchange` then calls `pumpWebSocket`, which copies frames both ways
  (client→origin and origin→client), persists each via `store.InsertWSMessage`
  (dir `c2s`/`s2c`), and forwards raw bytes unchanged.
- **store**: `ws_messages` DAOs (`InsertWSMessage`, `ListWSMessages`).
- **core/app**: `ListWSMessages` and `ReplayWSFrame` (replays a stored frame to
  the origin over a fresh connection). Frontend History shows a WebSocket frames
  section with per-frame replay.

### Phase 9 implementation notes (Convert workflows & goja)

- **workflow**: node graph executor. Node types `input`, `base64`, `url`, `hex`,
  `hash` (md5/sha1/sha256), `jsonpath` (dotted path), `regex` (replace),
  `js` (goja sandbox — no net/fs exposed), `ifelse` (regex branch), `output`.
  `Run` follows edges from the input node, records per-node steps, and returns
  the final output. Tests cover base64 roundtrip, hash+JSON, if/else branching,
  JS nodes, and sandbox isolation (`fetch` is undefined).
- **store**: `workflows` table (migration `0003`) + DAOs.
- **passive**: enabled passive workflows run on each stored exchange in the
  flush loop; when a workflow changes the request it creates an info finding.
- **core/app**: `RunWorkflow`, workflow CRUD, passive reload; bindings
  regenerated. Frontend adds a **Convert** section using React Flow
  (`@xyflow/react`): node palette, draggable/connectable graph, per-node config,
  run + output, save/load, and a passive toggle.

### Settings implementation notes

- **settings**: preferences live in `<UserConfigDir>/lantern/settings.json`
  (dir `0700`, file `0600`, atomic temp-file rename). Defaults keep the proxy on
  `127.0.0.1:8080`, auto-start enabled, dark theme and **retention disabled** so
  captured traffic is never deleted implicitly. The package is Wails-free.
- **store**: `PruneHistory` deletes exchanges older than a configured age and/or
  beyond a row cap in batches (never loading all ids), removes stale FTS rows and
  lets dependent rows cascade. `StorageInfo` reports path/size/count and
  `Vacuum` reclaims disk space.
- **proxy**: the stored-body cap now truncates only the copy written to SQLite
  and rewrites `Content-Length` in that copy; bytes forwarded to the
  client/origin remain byte-exact.
- **core/app**: `GetSettings`/`SaveSettings`, `ProxyConfig`, `DataDir`,
  `CACertPEM`, `StorageInfo`, `PruneHistory` and `Vacuum` bindings. Saving a
  listener-related change restarts a running proxy; `pruneOnStart` applies
  retention when a project opens. CA export works even while the proxy is down.
- **frontend**: History now starts from the persisted `ProxyConfig` and respects
  `autoStartProxy`. The Settings view covers proxy, CA export, retention, theme
  and about/reset; pure helpers in `lib/settings.ts` are unit-tested. Themes are
  a `:root[data-theme="light"]` token swap applied to `<html>`; no CSS files
  beyond token definitions.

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
| `settings` | JSON preferences, defaults, validation | Settings |

## Build & test

- `make check` runs `go vet`, `go test`, frontend typecheck and frontend tests.
- Go commands scope to `. ./internal/...` because the Wails-generated
  `build/ios` and `build/android` main packages only compile under mobile build
  tags.
- Integration tests use local `httptest`/TLS servers through the real proxy (no
  Docker required).
- `internal/core/integration_test.go` is the automated dogfood pass: it starts
  the real proxy, browses a local origin through it, searches via HTTPQL,
  replays a request, then creates a finding and exports a Markdown report.
- `wails3 build` (with `PACKAGE_MANAGER=pnpm`) produces `bin/lantern`.