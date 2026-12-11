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
 * Sépare les sessions ouvertes et fermées.
 * @param {Session[]} list
 * @param {number} now
 */
export function splitSessions(list, now) {
  const sorted = sortSessions(list, now);
  return {
    open: sorted.filter((s) => s.state !== 'closed'),
    closed: sorted.filter((s) => s.state === 'closed'),
  };
}

/**
 * Nombre de sessions « à traiter » : en attente ou en erreur.
 * @param {Session[]} list
 * @param {number} now
 */
export function todoCount(list, now) {
  return list.filter((s) => {
    const st = effectiveState(s, now);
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
