-- Phase 9: convert/scripting workflows.
CREATE TABLE IF NOT EXISTS workflows (
  id      INTEGER PRIMARY KEY,
  name    TEXT,
  graph   TEXT,             -- JSON node graph
  enabled INTEGER NOT NULL DEFAULT 1,
  passive INTEGER NOT NULL DEFAULT 0
);