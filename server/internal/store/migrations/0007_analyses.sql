-- Phase 4 : analyses par claude -p (D33). La table analyses existe depuis
-- 0001 ; on y ajoute l'origine et le coût de chaque analyse.

ALTER TABLE analyses ADD COLUMN machine TEXT NOT NULL DEFAULT '';
ALTER TABLE analyses ADD COLUMN model TEXT NOT NULL DEFAULT '';
ALTER TABLE analyses ADD COLUMN trigger TEXT NOT NULL DEFAULT 'manual';
ALTER TABLE analyses ADD COLUMN cost_usd REAL NOT NULL DEFAULT 0;
ALTER TABLE analyses ADD COLUMN duration_ms INTEGER NOT NULL DEFAULT 0;
ALTER TABLE analyses ADD COLUMN num_turns INTEGER NOT NULL DEFAULT 0;
