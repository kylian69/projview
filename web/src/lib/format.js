// Libellés, couleurs et formats d'affichage (fonctions pures, testées).

/** Durée sans événement au-delà de laquelle une session est « silencieuse » (30 min). */
export const SILENT_AFTER_MS = 30 * 60 * 1000;

/** @type {Record<string, { label: string, tone: string, rank: number }>} */
const STATES = {
  waiting: { label: 'Attend ton action', tone: 'waiting', rank: 0 },
  error: { label: 'En erreur', tone: 'error', rank: 1 },
  limited: { label: 'En pause (limite)', tone: 'paused', rank: 1.5 },
  working: { label: 'Travaille', tone: 'working', rank: 2 },
  idle: { label: 'Tour terminé', tone: 'idle', rank: 3 },
  silent: { label: 'Silencieuse', tone: 'muted', rank: 4 },
  unknown: { label: 'État inconnu', tone: 'muted', rank: 5 },
  closed: { label: 'Fermée', tone: 'muted', rank: 6 },
};

/** @param {string} state */
export function stateInfo(state) {
  return STATES[state] ?? STATES.unknown;
}

/** @type {Record<string, string>} */
const REASONS = {
  permission: 'Permission demandée',
  input: 'Réponse attendue',
  elicitation: 'Formulaire à remplir',
  idle: 'Prochaine consigne attendue',
};

/** @param {string | undefined} reason */
export function reasonLabel(reason) {
  return (reason && REASONS[reason]) || 'Action attendue';
}

/**
 * État affiché : « silencieuse » si la session n'est pas fermée et n'a rien
 * envoyé depuis 30 min (même règle que le serveur, recalculée avec l'heure locale).
 * @param {{ state: string, last_event_at: string, limited_until?: string, resume_at?: string }} s
 * @param {number} now
 */
export function effectiveState(s, now) {
  if (s.state === 'limited') {
    // En pause jusqu'à une heure après la levée ou la reprise prévue (D32).
    const until = Math.max(
      Date.parse(s.limited_until ?? '') || 0,
      Date.parse(s.resume_at ?? '') || 0,
    );
    if (until && now < until + 3600 * 1000) return 'limited';
  }
  if (s.state !== 'closed' && s.state !== 'silent') {
    const last = Date.parse(s.last_event_at);
    if (!Number.isNaN(last) && now - last > SILENT_AFTER_MS) return 'silent';
  }
  return s.state;
}

/** @param {string} cwd */
export function folderName(cwd) {
  if (!cwd) return '(dossier inconnu)';
  const parts = cwd.replace(/\\/g, '/').replace(/\/+$/, '').split('/');
  return parts[parts.length - 1] || cwd;
}

/**
 * Où travaille une session, en bref : la branche pour un worktree (copie
 * secondaire du projet sur la machine), sinon le nom du dossier.
 * @param {{ cwd: string, branch?: string, worktree?: boolean }} s
 */
export function placeName(s) {
  return s.worktree && s.branch ? s.branch : folderName(s.cwd);
}

/** @param {string} id */
export function shortId(id) {
  return (id ?? '').slice(0, 8);
}

/**
 * Durée écoulée lisible : « à l'instant », « il y a 5 min », « il y a 2 h », « il y a 3 j ».
 * @param {string} iso
 * @param {number} now
 */
export function timeAgo(iso, now) {
  const t = Date.parse(iso);
  if (Number.isNaN(t)) return '';
  const s = Math.max(0, Math.round((now - t) / 1000));
  if (s < 10) return "à l'instant";
  if (s < 60) return `il y a ${s} s`;
  const m = Math.floor(s / 60);
  if (m < 60) return `il y a ${m} min`;
  const h = Math.floor(m / 60);
  if (h < 24) return `il y a ${h} h`;
  return `il y a ${Math.floor(h / 24)} j`;
}

/**
 * Heure locale HH:MM:SS.
 * @param {string} iso
 */
export function clock(iso) {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  return d.toLocaleTimeString('fr-FR', { hour: '2-digit', minute: '2-digit', second: '2-digit' });
}

/** @type {Record<string, string>} */
const EVENTS = {
  'projview:resume': 'Reprise automatique',
  SessionStart: 'Début de session',
  SessionEnd: 'Fin de session',
  UserPromptSubmit: 'Prompt',
  PreToolUse: 'Outil',
  PostToolUse: 'Outil terminé',
  PostToolUseFailure: 'Outil en échec',
  PermissionRequest: 'Permission demandée',
  PermissionDenied: 'Permission refusée',
  Notification: 'Notification',
  Stop: 'Tour terminé',
  StopFailure: "Erreur d'API",
  SubagentStart: 'Sous-agent lancé',
  SubagentStop: 'Sous-agent terminé',
  TaskCreated: 'Tâche créée',
  TaskCompleted: 'Tâche terminée',
  PreCompact: 'Compaction',
  PostCompact: 'Compaction terminée',
};

/** @param {string} type */
export function eventLabel(type) {
  return EVENTS[type] ?? type;
}

/** @param {string} type */
export function eventTone(type) {
  if (type === 'PermissionRequest' || type === 'Notification') return 'waiting';
  if (type === 'PostToolUseFailure' || type === 'StopFailure' || type === 'PermissionDenied')
    return 'error';
  if (type === 'Stop' || type === 'TaskCompleted') return 'idle';
  if (type === 'UserPromptSubmit' || type === 'projview:resume') return 'working';
  return 'muted';
}

/** @param {string} model */
export function modelName(model) {
  return (model ?? '').replace(/^claude-/, '');
}
