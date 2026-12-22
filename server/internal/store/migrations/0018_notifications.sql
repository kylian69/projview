-- Phase 12 : dernière notification de chaque conversation, lue ou non, partagée
-- entre les appareils. Une ligne par session : une nouvelle alerte remplace la
-- précédente. dedup_key est l'épisode : le même envoyé sur plusieurs canaux ou
-- appareils ne compte qu'une fois.
CREATE TABLE notifications (
    session_id  TEXT PRIMARY KEY REFERENCES sessions(id) ON DELETE CASCADE,
    kind        TEXT NOT NULL,
    dedup_key   TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    read_at     TEXT NOT NULL DEFAULT ''
);
CREATE INDEX notifications_created ON notifications(created_at);
