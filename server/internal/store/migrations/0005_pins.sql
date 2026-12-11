-- Phase 3 bis : épingle des sessions (D29). Vide : session non épinglée.

ALTER TABLE sessions ADD COLUMN pinned_at TEXT NOT NULL DEFAULT '';
CREATE INDEX sessions_pinned ON sessions (pinned_at) WHERE pinned_at != '';
