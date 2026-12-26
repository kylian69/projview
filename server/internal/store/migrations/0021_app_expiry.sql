-- Rappel Discord avant l'expiration de l'app iPhone (D54). Une seule ligne :
-- une seule app est installée.
CREATE TABLE app_expiry (
    id         INTEGER PRIMARY KEY CHECK (id = 1),
    expires_at TEXT    NOT NULL, -- fin de validité transmise par l'app
    reminded   INTEGER NOT NULL DEFAULT 0 -- dernier rappel parti : 0 aucun, 1 à 48 h, 2 à 24 h, 3 à l'expiration
);
