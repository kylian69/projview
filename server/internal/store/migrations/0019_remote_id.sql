-- Phase 13 : identifiant Remote Control d'une session Claude Code
-- (https://claude.ai/code/session_…), envoyé par le client. Vide pour Codex et
-- pour un terminal sans Remote Control.
ALTER TABLE sessions ADD COLUMN remote_id TEXT NOT NULL DEFAULT '';

-- Sessions déjà connues : le worktree créé par Remote Control porte le même
-- identifiant (.claude/worktrees/bridge-cse_X pour session_X).
UPDATE sessions SET remote_id = (
    SELECT CASE WHEN length(id) BETWEEN 10 AND 64 AND id NOT GLOB '*[^A-Za-z0-9]*'
        THEN 'session_' || id ELSE '' END
    FROM (SELECT substr(tail, 1, instr(tail || '/', '/') - 1) AS id
        FROM (SELECT substr(sessions.cwd, instr(sessions.cwd, '/worktrees/bridge-cse_') + 22) AS tail)))
WHERE instr(cwd, '/worktrees/bridge-cse_') > 0 AND agent = 'claude';
