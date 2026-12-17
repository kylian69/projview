// Réducteurs de l'état côté navigateur (fonctions pures, testées).
import { effectiveState, stateInfo } from './format.js';

/**
 * @typedef {{ id: string, state: string, last_event_at: string, [k: string]: any }} Session
 * @typedef {{ id: number, session_id: string, type: string, ts: string, [k: string]: any }} Event
 */

/**
 * Remplace ou ajoute une session reçue par le flux.
 * @param {Session[]} list
 * @param {Session} s
 * @returns {Session[]}
 */
export function upsertSession(list, s) {
  const i = list.findIndex((x) => x.id === s.id);
  if (i < 0) return [s, ...list];
  const out = list.slice();
  out[i] = s;
  return out;
}

/** Durée pendant laquelle une session fermée reste listée (comme le serveur). */
export const CLOSED_VISIBLE_MS = 24 * 3600 * 1000;

/**
 * Remplace, ajoute ou retire une session reçue : une session fermée depuis
 * plus de 24 h et non épinglée quitte la liste (désépinglée ailleurs).
 * @param {Session[]} list
 * @param {Session} s
 * @param {number} now
 * @returns {Session[]}
 */
export function applySession(list, s, now) {
  const stale =
    s.state === 'closed' &&
    !s.pinned_at &&
    s.ended_at &&
    now - Date.parse(s.ended_at) > CLOSED_VISIBLE_MS;
  if (stale) return list.filter((x) => x.id !== s.id);
  return upsertSession(list, s);
}

/**
 * Trie les sessions : celles qui demandent une action d'abord, puis par
 * dernière activité.
 * @param {Session[]} list
 * @param {number} now
 */
export function sortSessions(list, now) {
  return list.slice().sort((a, b) => {
    const ra = stateInfo(effectiveState(a, now)).rank;
    const rb = stateInfo(effectiveState(b, now)).rank;
    if (ra !== rb) return ra - rb;
    return b.last_event_at.localeCompare(a.last_event_at);
  });
}

/**
 * Sépare les sessions épinglées (dernière épinglée en tête), puis les autres
 * ouvertes et fermées. Une session épinglée n'apparaît qu'une fois.
 * @param {Session[]} list
 * @param {number} now
 */
export function splitSessions(list, now) {
  const sorted = sortSessions(list, now);
  const rest = sorted.filter((s) => !s.pinned_at);
  return {
    pinned: sorted
      .filter((s) => s.pinned_at)
      .sort((a, b) => b.pinned_at.localeCompare(a.pinned_at)),
    open: rest.filter((s) => s.state !== 'closed'),
    closed: rest.filter((s) => s.state === 'closed'),
  };
}

/**
 * Nombre de sessions « à traiter » : en attente, en erreur, ou en pause sans
 * reprise automatique prévue (D32).
 * @param {Session[]} list
 * @param {number} now
 */
export function todoCount(list, now) {
  return list.filter((s) => {
    const st = effectiveState(s, now);
    if (st === 'limited') return !s.resume_at || !!s.autoresume_cancelled;
    return st === 'waiting' || st === 'error';
  }).length;
}

/**
 * Ajoute des événements au fil (sans doublon), du plus récent au plus ancien.
 * Les événements arrivés en retard (file d'attente du client) sont replacés
 * à leur heure.
 * @param {Event[]} feed
 * @param {Event[]} incoming
 * @returns {Event[]}
 */
export function mergeEvents(feed, incoming) {
  const byId = new Map(feed.map((e) => [e.id, e]));
  for (const e of incoming) byId.set(e.id, e);
  return [...byId.values()].sort((a, b) => b.ts.localeCompare(a.ts) || b.id - a.id);
}

/**
 * Plus petit identifiant du fil (pour charger les événements plus anciens).
 * @param {Event[]} feed
 */
export function oldestId(feed) {
  return feed.reduce((min, e) => (e.id < min ? e.id : min), Infinity);
}

/** Types d'événements qui peuvent changer la liste des tâches. */
const TASK_EVENTS = new Set(['TaskCreated', 'TaskCompleted']);
const TASK_TOOLS = new Set(['TaskCreate', 'TaskUpdate', 'TodoWrite']);

/** @param {Event} e */
export function touchesTasks(e) {
  return TASK_EVENTS.has(e.type) || (e.type === 'PostToolUse' && TASK_TOOLS.has(e.tool));
}

/** Événements gardés par le filtre « prompts, erreurs et attentes ». */
const ESSENTIAL = new Set([
  'UserPromptSubmit',
  'PermissionRequest',
  'PermissionDenied',
  'Notification',
  'StopFailure',
  'PostToolUseFailure',
  'projview:resume',
]);

/** @param {Event} e */
function toolUseId(e) {
  const c = e.content;
  return c && typeof c === 'object' && typeof c.tool_use_id === 'string' ? c.tool_use_id : '';
}

/**
 * @typedef {{ key: number, e: Event, status?: 'ok' | 'fail' | 'running', ms?: number }} FeedRow
 */

/**
 * Lignes du fil d'événements (phase 10, F5) : l'appel d'un outil
 * (PreToolUse) et son résultat (PostToolUse ou PostToolUseFailure) sont
 * fusionnés par tool_use_id en une ligne, avec la durée et l'issue.
 * essential ne garde que les prompts, les erreurs et les attentes.
 * @param {Event[]} feed du plus récent au plus ancien
 * @param {boolean} [essential]
 * @returns {FeedRow[]}
 */
export function feedRows(feed, essential = false) {
  /** @type {Map<string, Event>} */
  const results = new Map();
  for (const e of feed) {
    const id = toolUseId(e);
    if (id && (e.type === 'PostToolUse' || e.type === 'PostToolUseFailure')) results.set(id, e);
  }
  /** @type {Set<string>} */
  const paired = new Set();
  /** @type {FeedRow[]} */
  const rows = [];
  for (const e of feed) {
    const id = toolUseId(e);
    if (e.type === 'PreToolUse') {
      const done = id ? results.get(id) : undefined;
      if (done) paired.add(id);
      const fail = done?.type === 'PostToolUseFailure';
      if (essential && !fail) continue;
      /** @type {FeedRow} */
      const row = { key: e.id, e, status: done ? (fail ? 'fail' : 'ok') : 'running' };
      if (done) {
        const ms = Date.parse(done.ts) - Date.parse(e.ts);
        if (ms >= 0) row.ms = ms;
        // Ligne placée à l'heure du résultat : le fil reste trié.
        row.e = { ...e, ts: done.ts, summary: e.summary || done.summary };
      }
      rows.push(row);
      continue;
    }
    if (id && (e.type === 'PostToolUse' || e.type === 'PostToolUseFailure')) continue;
    if (essential && !ESSENTIAL.has(e.type)) continue;
    rows.push({ key: e.id, e });
  }
  // Résultats dont l'appel n'est pas (encore) chargé : ligne seule.
  for (const [id, e] of results) {
    if (paired.has(id)) continue;
    if (essential && e.type !== 'PostToolUseFailure') continue;
    rows.push({ key: e.id, e, status: e.type === 'PostToolUseFailure' ? 'fail' : 'ok' });
  }
  return rows.sort((a, b) => b.e.ts.localeCompare(a.e.ts) || b.key - a.key);
}

/**
 * Durée d'un outil, lisible : « 850 ms », « 12 s », « 3 min 05 ».
 * @param {number} ms
 */
export function toolDuration(ms) {
  if (ms < 1000) return `${Math.round(ms)} ms`;
  const s = Math.round(ms / 1000);
  if (s < 60) return `${s} s`;
  return `${Math.floor(s / 60)} min ${String(s % 60).padStart(2, '0')}`;
}
