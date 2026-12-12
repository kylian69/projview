-- Phase 3 ter : pause après une limite d'usage et reprise automatique (D32).
-- limited_until : levée annoncée ; resume_at : reprise prévue par le client ;
-- resumes : reprises lancées ; autoresume_cancelled : reprise annulée depuis
-- l'interface (remis à 0 à chaque nouvelle limite).

ALTER TABLE sessions ADD COLUMN limited_until TEXT NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN resume_at TEXT NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN resumes INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sessions ADD COLUMN autoresume_cancelled INTEGER NOT NULL DEFAULT 0;
