-- Phase 7 : statistiques (D38). Résumés durables des événements, qui sont
-- purgés à 30 jours. Ni l'une ni l'autre table n'est purgée.
-- La reprise des événements déjà reçus est faite en Go (backfillStats).

-- Début de l'état courant de la session (le state_at change à chaque événement).
ALTER TABLE sessions ADD COLUMN span_start TEXT NOT NULL DEFAULT '';

-- Une ligne par état terminé : working, waiting (motif), limited, error.
CREATE TABLE state_spans (
    id          INTEGER PRIMARY KEY,
    session_id  TEXT    NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    state       TEXT    NOT NULL,
    reason      TEXT    NOT NULL DEFAULT '',
    start       TEXT    NOT NULL,
    seconds     REAL    NOT NULL
);
CREATE INDEX state_spans_start ON state_spans(start);
CREATE INDEX state_spans_session ON state_spans(session_id);

-- Compteurs par jour (fuseau du serveur) et par session : prompts, appels et
-- échecs d'outil, demandes d'autorisation, limites, reprises, erreurs.
CREATE TABLE daily_counts (
    day         TEXT    NOT NULL,
    session_id  TEXT    NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    kind        TEXT    NOT NULL,
    key         TEXT    NOT NULL DEFAULT '',
    n           INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (day, session_id, kind, key)
);
CREATE INDEX daily_counts_session ON daily_counts(session_id);

CREATE INDEX usage_ts ON usage(ts);
CREATE INDEX compactions_ts ON compactions(ts);
