// État partagé alimenté par /api/sessions puis par le flux SSE /api/stream.
import { api, AuthError } from './api.js';
import { upsertSession } from './sessions.js';

export const live = $state({
  /** @type {any[]} */
  sessions: [],
  connected: false,
  /** @type {'unknown' | 'ok' | 'needed'} */
  auth: 'unknown',
  error: '',
  loaded: false,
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

/** @type {EventSource | undefined} */
let es;

export function connect() {
  if (es) return;
  es = new EventSource('/api/stream');
  es.addEventListener('hello', () => {
    live.connected = true;
    refresh();
    emit({ type: 'resync' });
  });
  es.addEventListener('session', (m) => {
    live.sessions = upsertSession(live.sessions, JSON.parse(m.data));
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
