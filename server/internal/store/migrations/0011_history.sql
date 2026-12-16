-- Phase 8 : historique et recherche (D39). Index durable de ce qu'on veut
-- retrouver : prompts, commandes, fichiers modifiés, titres, tâches. Une
-- ligne par texte distinct et par session (n : nombre d'occurrences, ts : la
-- dernière). Le texte est déjà réduit et masqué (ingestion). La purge des
-- événements ne touche pas cette table ; PROJVIEW_HISTORY_RETENTION_DAYS la borne.
-- La reprise des événements déjà reçus est faite en Go (backfillHistory).

CREATE TABLE history_items (
    id          INTEGER PRIMARY KEY,
    session_id  TEXT    NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    ts          TEXT    NOT NULL,
    kind        TEXT    NOT NULL,   -- prompt, command, file, title, task
    text        TEXT    NOT NULL,
    n           INTEGER NOT NULL DEFAULT 1,
    UNIQUE (session_id, kind, text)
);
CREATE INDEX history_items_ts ON history_items(ts);

-- Texte intégral, insensible à la casse et aux accents.
CREATE VIRTUAL TABLE history_fts USING fts5(
    text, content='history_items', content_rowid='id',
    tokenize='unicode61 remove_diacritics 2'
);
CREATE TRIGGER history_items_ai AFTER INSERT ON history_items BEGIN
    INSERT INTO history_fts(rowid, text) VALUES (new.id, new.text);
END;
CREATE TRIGGER history_items_ad AFTER DELETE ON history_items BEGIN
    INSERT INTO history_fts(history_fts, rowid, text) VALUES ('delete', old.id, old.text);
END;
CREATE TRIGGER history_items_au AFTER UPDATE OF text ON history_items BEGIN
    INSERT INTO history_fts(history_fts, rowid, text) VALUES ('delete', old.id, old.text);
    INSERT INTO history_fts(rowid, text) VALUES (new.id, new.text);
END;
