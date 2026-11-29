-- Phase 5: mark exchanges whose request or response was rewritten by a rule.
ALTER TABLE requests ADD COLUMN modified INTEGER NOT NULL DEFAULT 0;