-- Phase 1 : sessions en direct (machine d'états, tâches, alertes, renvois).

-- Identifiant d'événement créé par le client : un renvoi est ignoré.
ALTER TABLE events ADD COLUMN uid TEXT;
CREATE UNIQUE INDEX events_uid ON events(uid) WHERE uid IS NOT NULL;

ALTER TABLE sessions ADD COLUMN state_at       TEXT    NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN waiting_reason TEXT    NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN waiting_detail TEXT    NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN waiting_since  TEXT    NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN error_detail   TEXT    NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN failure_streak INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sessions ADD COLUMN current_task   TEXT    NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN last_tool      TEXT    NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN last_summary   TEXT    NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN last_prompt    TEXT    NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN event_count    INTEGER NOT NULL DEFAULT 0;
CREATE INDEX sessions_state ON sessions(state);

-- Tâches de l'agent : identifiant Claude Code par session, forme « en cours ».
ALTER TABLE tasks ADD COLUMN active_form TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX tasks_session_external ON tasks(session_id, external_id);

-- Alertes : motif et détail de l'attente, épisode concerné.
ALTER TABLE alerts ADD COLUMN reason        TEXT NOT NULL DEFAULT '';
ALTER TABLE alerts ADD COLUMN detail        TEXT NOT NULL DEFAULT '';
ALTER TABLE alerts ADD COLUMN waiting_since TEXT NOT NULL DEFAULT '';

-- Sessions créées avant cette migration : compteur d'événements.
UPDATE sessions SET event_count = (SELECT COUNT(*) FROM events WHERE events.session_id = sessions.id);
