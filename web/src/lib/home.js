// Filtres et tris de « Toutes les conversations » (phase 12) ; fonctions pures.
import { parseAgent } from './agents.js';
import { effectiveState, placeName } from './format.js';
import { isUnread } from './notifications.js';
import { sortSessions } from './sessions.js';

/**
 * @typedef {{ q: string, project: string, agent: string, state: string, machine: string,
 *   unread: boolean, sort: string }} HomeFilters
 */

/** Tris proposés ; le premier est le classement habituel. */
export const SORTS = [
  { key: 'priority', label: "Priorité d'intervention" },
  { key: 'activity', label: 'Dernière activité' },
  { key: 'notification', label: 'Dernière notification' },
  { key: 'created', label: 'Date de création' },
  { key: 'title', label: 'Titre' },
];

/** États proposés, dans l'ordre d'affichage. */
export const STATE_FILTERS = ['waiting', 'error', 'limited', 'working', 'idle', 'silent', 'closed'];

export const HOME_KEY = 'projview.home';

/** @returns {HomeFilters} */
export function defaultFilters() {
  return {
    q: '',
    project: '',
    agent: '',
    state: '',
    machine: '',
    unread: false,
    sort: SORTS[0].key,
  };
}

/**
 * Filtres gardés dans ce navigateur ; toute valeur inconnue est ignorée.
 * @param {Pick<Storage, 'getItem'> | undefined} [storage]
 * @returns {HomeFilters}
 */
export function loadFilters(storage = globalThis.localStorage) {
  const f = defaultFilters();
  try {
    const v = JSON.parse(storage?.getItem(HOME_KEY) ?? '{}') ?? {};
    const text = (/** @type {any} */ x) => (typeof x === 'string' ? x.slice(0, 200) : '');
    f.q = text(v.q);
    f.project = text(v.project);
    f.machine = text(v.machine);
    f.agent = parseAgent(v.agent);
    if (STATE_FILTERS.includes(v.state)) f.state = v.state;
    f.unread = v.unread === true;
    if (SORTS.some((s) => s.key === v.sort)) f.sort = v.sort;
  } catch {
    // stockage illisible ou interdit : valeurs par défaut
  }
  return f;
}

/**
 * @param {HomeFilters} f
 * @param {Pick<Storage, 'setItem'> | undefined} [storage]
 */
export function saveFilters(f, storage = globalThis.localStorage) {
  try {
    storage?.setItem(HOME_KEY, JSON.stringify(f));
  } catch {
    // stockage plein ou interdit : les filtres valent pour cette page
  }
}

/**
 * Nombre de filtres actifs ; le tri n'en est pas un.
 * @param {HomeFilters} f
 */
export function activeCount(f) {
  return [f.q.trim(), f.project, f.agent, f.state, f.machine, f.unread].filter(Boolean).length;
}

/** @param {HomeFilters} f */
export function isDefault(f) {
  return activeCount(f) === 0 && f.sort === SORTS[0].key;
}

/** Texte comparé sans accents ni majuscules. @param {string} s */
function fold(s) {
  return s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();
}

/**
 * Titre d'une conversation, tel qu'affiché.
 * @param {any} s
 * @returns {string}
 */
export function sessionTitle(s) {
  return s.title || s.current_task || s.last_prompt || placeName(s);
}

/**
 * Conversations filtrées et triées.
 * @param {any[]} list
 * @param {HomeFilters} f
 * @param {import('./notifications.js').NotificationMap} notes
 * @param {number} now
 * @returns {any[]}
 */
export function homeList(list, f, notes, now) {
  const words = fold(f.q).split(/\s+/).filter(Boolean);
  const kept = list.filter((s) => {
    if (f.project && String(s.project_id || 'none') !== f.project) return false;
    if (f.agent && s.agent !== f.agent) return false;
    if (f.machine && s.machine !== f.machine) return false;
    if (f.state && effectiveState(s, now) !== f.state) return false;
    if (f.unread && !isUnread(notes[s.id])) return false;
    if (!words.length) return true;
    const title = fold(`${s.title || ''} ${sessionTitle(s)}`);
    return words.every((w) => title.includes(w));
  });
  const out = sortSessions(kept, now);
  /** @param {(s: any) => string} key */
  const recent = (key) => out.sort((a, b) => key(b).localeCompare(key(a)));
  switch (f.sort) {
    case 'activity':
      return recent((s) => s.last_event_at);
    case 'notification':
      // Sans notification : chaîne vide, donc en fin de liste.
      return recent((s) => notes[s.id]?.created_at ?? '');
    case 'created':
      return recent((s) => s.started_at);
    case 'title':
      return out.sort((a, b) =>
        sessionTitle(a).localeCompare(sessionTitle(b), 'fr', {
          sensitivity: 'base',
          numeric: true,
        }),
      );
    default:
      return out;
  }
}

/**
 * Choix proposés par les filtres, d'après les conversations affichables. Une
 * valeur choisie mais disparue reste proposée, pour pouvoir la retirer.
 * @param {any[]} list
 * @param {HomeFilters} f
 */
export function filterChoices(list, f) {
  /** @type {Map<string, string>} */
  const projects = new Map();
  /** @type {Set<string>} */
  const machines = new Set();
  for (const s of list) {
    if (s.project_id)
      projects.set(String(s.project_id), s.project_name || `Projet ${s.project_id}`);
    else projects.set('none', 'Hors projet');
    if (s.machine) machines.add(s.machine);
  }
  if (f.project && !projects.has(f.project)) projects.set(f.project, 'Projet choisi');
  if (f.machine) machines.add(f.machine);
  return {
    projects: [...projects]
      .map(([key, label]) => ({ key, label }))
      .sort((a, b) => a.label.localeCompare(b.label, 'fr')),
    machines: [...machines].sort((a, b) => a.localeCompare(b, 'fr')),
  };
}
