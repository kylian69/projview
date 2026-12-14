-- Phase 6 : réponse aux demandes d'autorisation depuis l'interface (D36).
-- remote_permissions : la fonction est activée pour le projet (0 par défaut).
-- permission_requests : une ligne par demande transmise par « projview
-- permission » ; status pending → allowed | denied | expired | answered_elsewhere.

ALTER TABLE projects ADD COLUMN remote_permissions INTEGER NOT NULL DEFAULT 0;

CREATE TABLE permission_requests (
	id          TEXT PRIMARY KEY,
	session_id  TEXT NOT NULL,
	project_id  INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
	machine     TEXT NOT NULL,
	cwd         TEXT NOT NULL,
	tool        TEXT NOT NULL,
	summary     TEXT NOT NULL,
	tool_input  TEXT NOT NULL,
	status      TEXT NOT NULL DEFAULT 'pending',
	created_at  TEXT NOT NULL,
	expires_at  TEXT NOT NULL,
	answered_at TEXT NOT NULL DEFAULT '',
	answered_via TEXT NOT NULL DEFAULT ''
);
CREATE INDEX permission_requests_session ON permission_requests (session_id, status);
CREATE INDEX permission_requests_status ON permission_requests (status);
