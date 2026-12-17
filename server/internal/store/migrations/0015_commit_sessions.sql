-- Phase 10 (F4) : commits rattachés à la session pendant laquelle ils ont été
-- faits. machine et root_path : instantané qui a apporté le commit (vides pour
-- les commits plus anciens, rattachés par la reprise quand une seule session
-- du projet convient).
ALTER TABLE commits ADD COLUMN session_id TEXT REFERENCES sessions(id) ON DELETE SET NULL;
ALTER TABLE commits ADD COLUMN machine TEXT NOT NULL DEFAULT '';
ALTER TABLE commits ADD COLUMN root_path TEXT NOT NULL DEFAULT '';
CREATE INDEX commits_session ON commits(session_id, ts);
