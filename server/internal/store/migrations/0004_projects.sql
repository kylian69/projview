-- Phase 3 : projets, instantanés, commits, sessions importées (D25 à D27).

ALTER TABLE projects ADD COLUMN description TEXT NOT NULL DEFAULT '';
ALTER TABLE projects ADD COLUMN web_url TEXT NOT NULL DEFAULT '';
ALTER TABLE projects ADD COLUMN has_claude_md INTEGER NOT NULL DEFAULT 0;
ALTER TABLE projects ADD COLUMN updated_at TEXT NOT NULL DEFAULT '';

ALTER TABLE project_roots ADD COLUMN branch TEXT NOT NULL DEFAULT '';
ALTER TABLE project_roots ADD COLUMN git INTEGER NOT NULL DEFAULT 0;
ALTER TABLE project_roots ADD COLUMN last_snapshot_at TEXT NOT NULL DEFAULT '';

-- Un instantané par racine (machine + chemin). Seul le dernier de chaque
-- racine garde son détail (dossiers, cases, TODO…) ; les autres ne gardent
-- que les compteurs qui tracent la progression (D26).
ALTER TABLE snapshots ADD COLUMN root_path TEXT NOT NULL DEFAULT '';
ALTER TABLE snapshots ADD COLUMN file_count INTEGER NOT NULL DEFAULT 0;
ALTER TABLE snapshots ADD COLUMN todo_count INTEGER NOT NULL DEFAULT 0;
ALTER TABLE snapshots ADD COLUMN detail TEXT NOT NULL DEFAULT '';
CREATE INDEX snapshots_root ON snapshots(project_id, machine, root_path, taken_at);

CREATE TABLE commits (
    id            INTEGER PRIMARY KEY,
    project_id    INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    hash          TEXT    NOT NULL,
    ts            TEXT    NOT NULL,
    subject       TEXT    NOT NULL DEFAULT '',
    files         INTEGER NOT NULL DEFAULT 0,
    UNIQUE (project_id, hash)
);
CREATE INDEX commits_project_ts ON commits(project_id, ts);

ALTER TABLE sessions ADD COLUMN title TEXT NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN imported INTEGER NOT NULL DEFAULT 0;
CREATE INDEX sessions_project_started ON sessions(project_id, started_at);
