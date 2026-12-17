-- Phase 10 (F3) : résumé quotidien sur Discord. Une ligne par jour résumé,
-- réservée avant l'envoi : un seul résumé par jour, même après un redémarrage.
CREATE TABLE digests (
    day     TEXT PRIMARY KEY, -- jour résumé (AAAA-MM-JJ, fuseau PROJVIEW_TZ)
    sent_at TEXT NOT NULL
);
