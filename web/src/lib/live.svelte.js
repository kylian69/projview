// État partagé alimenté par /api/sessions puis par le flux SSE /api/stream.
import {
  answerPermission,
  api,
  ApiError,
  AuthError,
  readNotification,
  readNotifications,
  setAutoresume,
  setPin,
} from './api.js';
import { applyNotification, applyReadUntil } from './notifications.js';
import { applyPermission, pinErrorText } from './permissions.js';
import { applySession, upsertSession } from './sessions.js';
import { allowReplay, inQuiet, loadSettings, saveSettings, soundFor } from './settings.js';
import { play } from './sounds.js';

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
  /** Seuil d'alerte de contexte du serveur, en % (0 : aucun). */
  contextAlert: 0,
  /** Demandes d'autorisation en attente, par session (D36). @type {Record<string, any>} */
  permissions: {},
  /** Le serveur a un PIN pour autoriser (D40) ; null tant que /api/me n'a pas répondu. @type {boolean | null} */
  permissionPin: null,
  /** Dernière notification de chaque conversation. @type {import('./notifications.js').NotificationMap} */
  notifications: {},
  notificationsLoaded: false,
});

/** Réglages des sons, gardés dans ce navigateur (D30). */
export const prefs = $state(loadSettings());

export function savePrefs() {
  saveSettings($state.snapshot(prefs));
}

/** @type {Record<string, number>} */
const lastPlayed = {};

/**
 * Joue le son d'un changement d'état reçu en direct, selon les réglages.
 * @param {any} before
 * @param {any} after
 */
function ring(before, after) {
  const kind = soundFor(before, after, prefs, live.contextAlert);
  if (!kind || inQuiet(new Date(), prefs.quiet)) return;
  if (allowReplay(lastPlayed, kind, Date.now())) play(prefs.kinds[kind].sound, prefs.volume);
}

async function loadMe() {
  try {
    const r = await api('/api/me');
    live.contextAlert = Number(r.context_alert) || 0;
    live.permissionPin = r.permission_pin === true;
  } catch {
    // sans effet : le son de contexte reste muet
  }
}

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

export async function refreshPermissions() {
  try {
    const r = await api('/api/permissions');
    /** @type {Record<string, any>} */
    let m = {};
    for (const p of r.permissions) m = applyPermission(m, p);
    live.permissions = m;
  } catch {
    // sans effet : les boutons n'apparaissent pas
  }
}

export async function refreshNotifications() {
  try {
    const r = await api('/api/notifications');
    // Relecture complète, sans perdre une alerte arrivée pendant la requête.
    /** @type {import('./notifications.js').NotificationMap} */
    let m = {};
    for (const n of r.notifications) m = applyNotification(m, n);
    for (const n of Object.values(live.notifications)) {
      if (m[n.session_id]) m = applyNotification(m, n);
    }
    live.notifications = m;
    live.notificationsLoaded = true;
  } catch {
    // sans effet : relue à la prochaine reconnexion
  }
}

/**
 * Marque comme lue la notification affichée d'une conversation.
 * @param {import('./notifications.js').Notification} n
 */
export async function markRead(n) {
  try {
    live.notifications = applyNotification(
      live.notifications,
      await readNotification(n.session_id, n.key),
    );
  } catch (e) {
    if (e instanceof AuthError) live.auth = 'needed';
  }
}

/** @param {string} until date de la plus récente notification affichée */
export async function readAllNotifications(until) {
  try {
    const r = await readNotifications(until);
    live.notifications = applyReadUntil(live.notifications, r.until, r.read_at);
  } catch (e) {
    if (e instanceof AuthError) live.auth = 'needed';
    else notify(`Lecture impossible : ${e instanceof Error ? e.message : String(e)}`);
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
    refreshPermissions();
    refreshNotifications();
    loadMe();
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
    ring(before, s);
    // Une session nouvellement rattachée peut faire apparaître un projet.
    if (s.project_id && before?.project_id !== s.project_id) refreshProjectsSoon();
  });
  es.addEventListener('event', (m) => emit(JSON.parse(m.data)));
  es.addEventListener('permission', (m) => {
    live.permissions = applyPermission(live.permissions, JSON.parse(m.data));
  });
  es.addEventListener('notification', (m) => {
    live.notifications = applyNotification(live.notifications, JSON.parse(m.data));
  });
  es.addEventListener('notifications-read', (m) => {
    const r = JSON.parse(m.data);
    live.notifications = applyReadUntil(live.notifications, r.until, r.read_at);
  });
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

/**
 * Annule ou rétablit la reprise automatique d'une session en pause (D32).
 * @param {any} session
 * @param {boolean} enabled
 */
export async function toggleAutoresume(session, enabled) {
  try {
    const s = await setAutoresume(session.id, enabled);
    live.sessions = applySession(live.sessions, s, Date.now());
    return s;
  } catch (e) {
    if (e instanceof AuthError) live.auth = 'needed';
    else notify(`Reprise impossible à modifier : ${e instanceof Error ? e.message : String(e)}`);
    return session;
  }
}

/**
 * Répond à une demande d'autorisation. error porte le message d'une erreur
 * de PIN, à afficher dans la boîte (les autres erreurs passent par notify).
 * @param {any} p
 * @param {'allow' | 'deny'} decision
 * @param {string} [pin]
 * @returns {Promise<{ ok: boolean, error: string }>}
 */
export async function respondPermission(p, decision, pin = '') {
  try {
    const r = await answerPermission(p.id, decision, pin);
    live.permissions = applyPermission(live.permissions, r);
    return { ok: true, error: '' };
  } catch (e) {
    if (e instanceof AuthError) {
      live.auth = 'needed';
      return { ok: false, error: '' };
    }
    // Erreur de PIN : affichée dans la boîte, la demande reste ouverte.
    const pinError = e instanceof ApiError ? pinErrorText(e.body) : '';
    if (pinError) return { ok: false, error: pinError };
    notify(`Réponse non prise : ${e instanceof Error ? e.message : String(e)}`);
    // La demande a pu être close entre-temps : liste relue.
    refreshPermissions();
    return { ok: false, error: '' };
  }
}
