-- Revue du 16/12/2026 (D40) : connexions de l'interface révocables. Une ligne
-- par navigateur connecté ; « Déconnexion » la supprime. Le cookie porte
-- l'identifiant et sa signature (HMAC du jeton de lecture), jamais le jeton.
CREATE TABLE ui_sessions (
    id            TEXT PRIMARY KEY,
    created_at    TEXT NOT NULL,
    last_seen_at  TEXT NOT NULL
);
CREATE INDEX ui_sessions_last_seen ON ui_sessions(last_seen_at);
