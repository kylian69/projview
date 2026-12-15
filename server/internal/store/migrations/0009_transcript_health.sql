-- Surveillance du format des transcriptions (D37) : lignes que le client n'a
-- pas su lire, par version de Claude Code. Une alerte par version.
CREATE TABLE transcript_health (
    version     TEXT    PRIMARY KEY,
    first_seen  TEXT    NOT NULL,
    last_seen   TEXT    NOT NULL,
    read        INTEGER NOT NULL DEFAULT 0,
    unreadable  INTEGER NOT NULL DEFAULT 0,
    alerted_at  TEXT    NOT NULL DEFAULT ''
);
