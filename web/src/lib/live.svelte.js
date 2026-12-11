// État partagé alimenté par /api/sessions puis par le flux SSE /api/stream.
import { api, AuthError, setPin } from './api.js';
import { applySession, upsertSession } from './sessions.js';

export const live = $state({
  /** @type {any[]} */
  sessions: [],
  connected: false,
  /** @type {'unknown' | 'ok' | 'needed'} */
  auth: 'unknown',
  error: '',
  loaded: false,
  /** @type {any[]} */
  projects: [],
  projectsLoaded: false,
  /** Message bref affiché en haut de page (échec d'une épingle…). */
  notice: '',
});

/** @type {Set<(e: any) => void>} */
// eslint-disable-next-line svelte/prefer-svelte-reactivity -- liste d'abonnés, pas un état affiché
const listeners = new Set();

/**
 * Abonnement aux événements du flux ; reçoit aussi { type: 'resync' } après
 * chaque (re)connexion, pour recharger ce qui a pu être manqué.
 * @param {(e: any) => void} fn
 */
export function onLiveEvent(fn) {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

/** @param {any} e */
function emit(e) {
  for (const fn of listeners) fn(e);
}

export async function refresh() {
  try {
    const r = await api('/api/sessions');
    live.sessions = r.sessions;
    live.auth = 'ok';
    live.error = '';
    live.loaded = true;
  } catch (e) {
    if (e instanceof AuthError) {
      live.auth = 'needed';
      disconnect();
    } else {
      live.error = e instanceof Error ? e.message : String(e);
    }
  }
}

export async function refreshProjects() {
  try {
    const r = await api('/api/projects');
    live.projects = r.projects;
    live.projectsLoaded = true;
  } catch (e) {
    if (e instanceof AuthError) live.auth = 'needed';
  }
}

/** @type {ReturnType<typeof setTimeout> | undefined} */
let projectTimer;
/** Regroupe les rafales d'instantanés (plusieurs racines, import). */
function refreshProjectsSoon() {
  clearTimeout(projectTimer);
  projectTimer = setTimeout(refreshProjects, 800);
}

/** @type {EventSource | undefined} */
let es;

export function connect() {
  if (es) return;
  es = new EventSource('/api/stream');
  es.addEventListener('hello', () => {
    live.connected = true;
    refresh();
    refreshProjects();
    emit({ type: 'resync' });
  });
  es.addEventListener('project', (m) => {
    const p = JSON.parse(m.data);
    refreshProjectsSoon();
    emit({ type: 'project', id: p.id });
  });
  es.addEventListener('session', (m) => {
    const s = JSON.parse(m.data);
    const before = live.sessions.find((x) => x.id === s.id);
    live.sessions = applySession(live.sessions, s, Date.now());
    // Une session nouvellement rattachée peut faire apparaître un projet.
    if (s.project_id && before?.project_id !== s.project_id) refreshProjectsSoon();
  });
  es.addEventListener('event', (m) => emit(JSON.parse(m.data)));
  es.onerror = () => {
    live.connected = false;
    // EventSource se reconnecte seul, sauf après un refus (401) : il est alors fermé.
    if (es && es.readyState === EventSource.CLOSED) {
      es = undefined;
      refresh().then(() => {
        if (live.auth === 'ok') setTimeout(connect, 3000);
      });
    }
  };
}

export function disconnect() {
  es?.close();
  es = undefined;
  live.connected = false;
}

/** @type {ReturnType<typeof setTimeout> | undefined} */
let noticeTimer;
/** @param {string} msg */
export function notify(msg) {
  live.notice = msg;
  clearTimeout(noticeTimer);
  noticeTimer = setTimeout(() => (live.notice = ''), 5000);
}

/**
 * Épingle ou désépingle : affichage immédiat, annulé si le serveur refuse.
 * Les autres écrans l'apprennent par le flux (événement « session »).
 * @param {any} session
 */
export async function togglePin(session) {
  const pinned = !session.pinned_at;
  const before = live.sessions.find((x) => x.id === session.id) ?? session;
  // eslint-disable-next-line svelte/prefer-svelte-reactivity -- horodatage ponctuel, pas un état
  const optimistic = { ...before, pinned_at: pinned ? new Date().toISOString() : undefined };
  live.sessions = upsertSession(live.sessions, optimistic);
  try {
    const s = await setPin(session.id, pinned);
    live.sessions = applySession(live.sessions, s, Date.now());
    return s;
  } catch (e) {
    live.sessions = upsertSession(live.sessions, before);
    if (e instanceof AuthError) live.auth = 'needed';
    else notify(`Épingle impossible : ${e instanceof Error ? e.message : String(e)}`);
    return before;
  }
}
