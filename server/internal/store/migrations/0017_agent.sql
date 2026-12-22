-- Phase 12 : agent de la session (claude ou codex), déduit de l'identifiant
-- (D41). Colonne générée : rien à écrire à l'ingestion, rien à reprendre.
ALTER TABLE sessions ADD COLUMN agent TEXT GENERATED ALWAYS AS
    (CASE WHEN substr(id, 1, 6) = 'codex-' THEN 'codex' ELSE 'claude' END) VIRTUAL;
