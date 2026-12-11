-- Phase 2 : contexte et consommation (transcriptions et barre d'état).

-- Un enregistrement par message API, dédoublonné par message_id.
ALTER TABLE usage ADD COLUMN message_id            TEXT;
ALTER TABLE usage ADD COLUMN model                 TEXT    NOT NULL DEFAULT '';
ALTER TABLE usage ADD COLUMN sidechain             INTEGER NOT NULL DEFAULT 0;
ALTER TABLE usage ADD COLUMN agent_id              TEXT    NOT NULL DEFAULT '';
ALTER TABLE usage ADD COLUMN tool_calls            INTEGER NOT NULL DEFAULT 0;
ALTER TABLE usage ADD COLUMN cache_write_1h_tokens INTEGER NOT NULL DEFAULT 0;
ALTER TABLE usage ADD COLUMN context_tokens        INTEGER NOT NULL DEFAULT 0;
CREATE UNIQUE INDEX usage_session_message ON usage(session_id, message_id);

CREATE TABLE compactions (
    id           INTEGER PRIMARY KEY,
    session_id   TEXT    NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    uuid         TEXT    NOT NULL,
    ts           TEXT    NOT NULL,
    trigger      TEXT    NOT NULL DEFAULT '',
    pre_tokens   INTEGER NOT NULL DEFAULT 0,
    post_tokens  INTEGER NOT NULL DEFAULT 0,
    UNIQUE (session_id, uuid)
);

-- Contexte et totaux de la session.
ALTER TABLE sessions ADD COLUMN context_window  INTEGER NOT NULL DEFAULT 0;  -- fenêtre du modèle (hooks, barre d'état)
ALTER TABLE sessions ADD COLUMN compact_window  INTEGER NOT NULL DEFAULT 0;  -- fenêtre d'auto-compaction réglée (0 : auto)
ALTER TABLE sessions ADD COLUMN context_tokens  INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sessions ADD COLUMN context_at      TEXT    NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN tokens_in       INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sessions ADD COLUMN tokens_out      INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sessions ADD COLUMN cache_read      INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sessions ADD COLUMN cache_write     INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sessions ADD COLUMN cost_usd        REAL    NOT NULL DEFAULT 0;
ALTER TABLE sessions ADD COLUMN cost_unknown    INTEGER NOT NULL DEFAULT 0;  -- messages d'un modèle sans tarif
ALTER TABLE sessions ADD COLUMN messages        INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sessions ADD COLUMN tool_calls      INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sessions ADD COLUMN status_json     TEXT    NOT NULL DEFAULT '';  -- dernier instantané de la barre d'état
ALTER TABLE sessions ADD COLUMN context_alerted INTEGER NOT NULL DEFAULT 0;
