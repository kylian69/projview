-- Schéma initial (PLAN.md §3, modèle de données, première version).
-- Horodatages en texte RFC 3339 UTC (millisecondes), JSON en texte.

CREATE TABLE projects (
    id            INTEGER PRIMARY KEY,
    key           TEXT    NOT NULL UNIQUE,      -- remote normalisé, ou chemin + machine
    name          TEXT    NOT NULL,
    registered    INTEGER NOT NULL DEFAULT 0,   -- 0 : projet « non enregistré »
    stack         TEXT    NOT NULL DEFAULT '[]',
    created_at    TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

-- Racine d'un projet sur une machine donnée.
CREATE TABLE project_roots (
    project_id    INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    machine       TEXT    NOT NULL,
    path          TEXT    NOT NULL,
    PRIMARY KEY (machine, path)
);
CREATE INDEX project_roots_project ON project_roots(project_id);

CREATE TABLE snapshots (
    id            INTEGER PRIMARY KEY,
    project_id    INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    taken_at      TEXT    NOT NULL,
    machine       TEXT    NOT NULL DEFAULT '',
    branch        TEXT    NOT NULL DEFAULT '',
    last_commit   TEXT    NOT NULL DEFAULT '',
    commit_count  INTEGER NOT NULL DEFAULT 0,
    files_by_dir  TEXT    NOT NULL DEFAULT '{}',
    checked       INTEGER NOT NULL DEFAULT 0,
    checkbox_total INTEGER NOT NULL DEFAULT 0,
    todos         TEXT    NOT NULL DEFAULT '[]'
);
CREATE INDEX snapshots_project_time ON snapshots(project_id, taken_at);

CREATE TABLE sessions (
    id                  TEXT    PRIMARY KEY,    -- session_id de Claude Code
    project_id          INTEGER REFERENCES projects(id) ON DELETE SET NULL,
    machine             TEXT    NOT NULL DEFAULT '',
    os_user             TEXT    NOT NULL DEFAULT '',
    cwd                 TEXT    NOT NULL DEFAULT '',
    model               TEXT    NOT NULL DEFAULT '',
    permission_mode     TEXT    NOT NULL DEFAULT '',
    claude_code_version TEXT    NOT NULL DEFAULT '',
    transcript_path     TEXT    NOT NULL DEFAULT '',
    state               TEXT    NOT NULL DEFAULT 'unknown',
    started_at          TEXT    NOT NULL,
    ended_at            TEXT,
    last_event_at       TEXT    NOT NULL
);
CREATE INDEX sessions_project ON sessions(project_id);
CREATE INDEX sessions_last_event ON sessions(last_event_at);

CREATE TABLE events (
    id            INTEGER PRIMARY KEY,
    session_id    TEXT    NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    type          TEXT    NOT NULL,             -- hook_event_name
    ts            TEXT    NOT NULL,             -- horodatage côté machine
    received_at   TEXT    NOT NULL,             -- horodatage côté serveur
    machine       TEXT    NOT NULL DEFAULT '',
    tool          TEXT    NOT NULL DEFAULT '',
    summary       TEXT    NOT NULL DEFAULT '',
    content       TEXT    NOT NULL              -- JSON masqué
);
CREATE INDEX events_session_ts ON events(session_id, ts);
CREATE INDEX events_received ON events(received_at);

CREATE TABLE tasks (
    id            INTEGER PRIMARY KEY,
    session_id    TEXT    NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    external_id   TEXT    NOT NULL DEFAULT '',
    title         TEXT    NOT NULL,
    state         TEXT    NOT NULL DEFAULT 'created',  -- created, in_progress, completed
    updated_at    TEXT    NOT NULL
);
CREATE INDEX tasks_session ON tasks(session_id);

CREATE TABLE usage (
    id                  INTEGER PRIMARY KEY,
    session_id          TEXT    NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    ts                  TEXT    NOT NULL,
    context_pct         REAL,
    input_tokens        INTEGER NOT NULL DEFAULT 0,
    output_tokens       INTEGER NOT NULL DEFAULT 0,
    cache_read_tokens   INTEGER NOT NULL DEFAULT 0,
    cache_write_tokens  INTEGER NOT NULL DEFAULT 0,
    cost_usd            REAL
);
CREATE INDEX usage_session_ts ON usage(session_id, ts);

CREATE TABLE analyses (
    id            INTEGER PRIMARY KEY,
    project_id    INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    created_at    TEXT    NOT NULL,
    phase         TEXT    NOT NULL DEFAULT '',
    progress_pct  REAL,
    summary       TEXT    NOT NULL DEFAULT '',
    result        TEXT    NOT NULL DEFAULT '{}'  -- JSON complet produit par claude -p
);
CREATE INDEX analyses_project_time ON analyses(project_id, created_at);

CREATE TABLE alerts (
    id            INTEGER PRIMARY KEY,
    session_id    TEXT    NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    type          TEXT    NOT NULL,
    sent_at       TEXT    NOT NULL,
    acked_at      TEXT
);
CREATE INDEX alerts_session ON alerts(session_id);
