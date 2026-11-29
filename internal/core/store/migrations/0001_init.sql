-- Lantern initial schema (Phase 1).
-- One SQLite file per project (*.lantern). All timestamps are epoch milliseconds.

CREATE TABLE IF NOT EXISTS meta (
  key   TEXT PRIMARY KEY,
  value TEXT
);

CREATE TABLE IF NOT EXISTS requests (
  id         INTEGER PRIMARY KEY,
  source     TEXT NOT NULL,            -- proxy|replay|automate|import|workflow
  tls        INTEGER NOT NULL,
  host       TEXT NOT NULL,
  port       INTEGER NOT NULL,
  method     TEXT NOT NULL,
  path       TEXT NOT NULL,            -- includes query
  ext        TEXT,
  http_ver   TEXT,
  raw        BLOB NOT NULL,            -- raw request bytes
  raw_len    INTEGER NOT NULL,
  created_ms INTEGER NOT NULL,
  in_scope   INTEGER NOT NULL DEFAULT 0,
  origin_id  INTEGER REFERENCES requests(id),
  color      TEXT,
  note       TEXT
);
CREATE INDEX IF NOT EXISTS idx_req_host ON requests(host, id);
CREATE INDEX IF NOT EXISTS idx_req_created ON requests(created_ms);

CREATE TABLE IF NOT EXISTS responses (
  request_id   INTEGER PRIMARY KEY REFERENCES requests(id) ON DELETE CASCADE,
  code         INTEGER,
  raw          BLOB,                    -- raw response bytes
  raw_len      INTEGER,
  roundtrip_ms INTEGER,
  created_ms   INTEGER
);
CREATE INDEX IF NOT EXISTS idx_resp_code ON responses(code);

-- Searchable text (headers + text bodies up to a size cap; binaries skipped).
CREATE VIRTUAL TABLE IF NOT EXISTS search_idx USING fts5(
  req_text,
  resp_text,
  content='',
  tokenize='trigram'
);

CREATE TABLE IF NOT EXISTS ws_messages (
  id         INTEGER PRIMARY KEY,
  request_id INTEGER REFERENCES requests(id) ON DELETE CASCADE,
  dir        TEXT CHECK(dir IN ('c2s','s2c')),
  opcode     INTEGER,
  data       BLOB,
  created_ms INTEGER
);

CREATE TABLE IF NOT EXISTS filter_presets (
  id    INTEGER PRIMARY KEY,
  name  TEXT UNIQUE,
  alias TEXT UNIQUE,
  expr  TEXT
);

CREATE TABLE IF NOT EXISTS scope_rules (
  id      INTEGER PRIMARY KEY,
  kind    TEXT CHECK(kind IN ('allow','deny')),
  pattern TEXT
);

CREATE TABLE IF NOT EXISTS match_rules (
  id          INTEGER PRIMARY KEY,
  name        TEXT,
  enabled     INTEGER,
  target      TEXT, -- req_header|req_body|req_line|resp_header|resp_body|resp_status
  matcher     TEXT,
  is_regex    INTEGER,
  replacement TEXT,
  scope_only  INTEGER,
  ord         INTEGER
);

CREATE TABLE IF NOT EXISTS replay_collections (
  id   INTEGER PRIMARY KEY,
  name TEXT
);
CREATE TABLE IF NOT EXISTS replay_sessions (
  id            INTEGER PRIMARY KEY,
  collection_id INTEGER,
  name          TEXT,
  host          TEXT,
  port          INTEGER,
  tls           INTEGER,
  draft         BLOB
);
CREATE TABLE IF NOT EXISTS replay_entries (
  id         INTEGER PRIMARY KEY,
  session_id INTEGER REFERENCES replay_sessions(id) ON DELETE CASCADE,
  request_id INTEGER REFERENCES requests(id)
);

CREATE TABLE IF NOT EXISTS automate_sessions (
  id           INTEGER PRIMARY KEY,
  name         TEXT,
  template     BLOB,
  host         TEXT,
  port         INTEGER,
  tls          INTEGER,
  strategy     TEXT,
  payload_cfg  TEXT,
  concurrency  INTEGER,
  delay_ms     INTEGER
);
CREATE TABLE IF NOT EXISTS automate_tasks (
  id          INTEGER PRIMARY KEY,
  session_id  INTEGER,
  state       TEXT,
  started_ms  INTEGER,
  finished_ms INTEGER
);
CREATE TABLE IF NOT EXISTS automate_results (
  id           INTEGER PRIMARY KEY,
  task_id      INTEGER,
  request_id   INTEGER,
  payloads     TEXT,
  code         INTEGER,
  length       INTEGER,
  roundtrip_ms INTEGER,
  matched      INTEGER
);

CREATE TABLE IF NOT EXISTS findings (
  id          INTEGER PRIMARY KEY,
  request_id  INTEGER REFERENCES requests(id),
  title       TEXT,
  description TEXT,
  severity    TEXT,
  reporter    TEXT,
  created_ms  INTEGER
);