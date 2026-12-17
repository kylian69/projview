// Notifications Web Push (phase 10, D42) : abonnement de cet appareil,
// réglages gardés par le serveur, badge de l'application.
import { api } from './api.js';

/** Identifiant de l'appareil chez le serveur, gardé dans ce navigateur. */
export const DEVICE_KEY = 'projview.push.device';

/** Types de notification, dans l'ordre d'affichage. */
export const PUSH_KINDS = /** @type {const} */ ([
  'permission',
  'wait',
  'turn',
  'limit',
  'resume',
  'error',
  'context',
]);

/** @type {Record<string, string>} */
export const PUSH_LABELS = {
  permission: "Demande d'autorisation",
  wait: 'Question ou réponse attendue',
  turn: 'Fin de tour',
  limit: "Limite d'usage atteinte",
  resume: 'Reprise automatique lancée',
  error: 'Session en erreur',
  context: 'Contexte au-delà du seuil',
};

/**
 * Ce que permet ce navigateur.
 * - 'ok' : notifications possibles ;
 * - 'install' : iPhone ou iPad dans Safari, il faut d'abord ajouter projview
 *   à l'écran d'accueil et l'ouvrir depuis son icône ;
 * - 'unsupported' : navigateur sans Web Push.
 * @param {any} [win]
 * @returns {'ok' | 'install' | 'unsupported'}
 */
export function pushSupport(win = globalThis) {
  const nav = win.navigator ?? {};
  const ios =
    /iPhone|iPad|iPod/.test(nav.userAgent ?? '') ||
    (nav.platform === 'MacIntel' && nav.maxTouchPoints > 1);
  const standalone =
    nav.standalone === true || !!win.matchMedia?.('(display-mode: standalone)')?.matches;
  const capable = 'serviceWorker' in nav && 'PushManager' in win && 'Notification' in win;
  if (ios && !standalone) return 'install';
  return capable ? 'ok' : 'unsupported';
}

/**
 * Nom lisible de l'appareil, tiré du navigateur.
 * @param {string} ua
 * @param {boolean} [standalone]
 */
export function deviceLabel(ua, standalone = false) {
  let os = 'Ordinateur';
  if (/iPhone/.test(ua)) os = 'iPhone';
  else if (/iPad/.test(ua)) os = 'iPad';
  else if (/Android/.test(ua)) os = 'Android';
  else if (/Macintosh|Mac OS X/.test(ua)) os = 'Mac';
  else if (/Windows/.test(ua)) os = 'Windows';
  else if (/Linux/.test(ua)) os = 'Linux';
  let app = 'navigateur';
  if (standalone) app = 'application';
  else if (/Edg\//.test(ua)) app = 'Edge';
  else if (/Firefox\//.test(ua)) app = 'Firefox';
  else if (/Chrome\//.test(ua)) app = 'Chrome';
  else if (/Safari\//.test(ua)) app = 'Safari';
  return `${os} (${app})`;
}

/**
 * Clé publique VAPID (base64 URL) en octets, pour applicationServerKey.
 * @param {string} key
 */
export function keyBytes(key) {
  const b64 = key.replace(/-/g, '+').replace(/_/g, '/');
  const bin = atob(b64 + '='.repeat((4 - (b64.length % 4)) % 4));
  return Uint8Array.from(bin, (c) => c.charCodeAt(0));
}

/** @param {any} [storage] */
export function savedDevice(storage = globalThis.localStorage) {
  const n = Number(storage?.getItem(DEVICE_KEY));
  return Number.isInteger(n) && n > 0 ? n : null;
}

/** @param {number | null} id @param {any} [storage] */
export function saveDevice(id, storage = globalThis.localStorage) {
  if (id) storage?.setItem(DEVICE_KEY, String(id));
  else storage?.removeItem(DEVICE_KEY);
}

/** @param {typeof fetch} [fetcher] */
export function pushInfo(fetcher = fetch) {
  return api('/api/push', {}, fetcher);
}

const writeHeaders = { 'X-Projview': '1', 'Content-Type': 'application/json' };

/**
 * Message lisible pour un abonnement refusé par le navigateur.
 * @param {any} e
 */
export function subscribeError(e) {
  if (e?.name === 'NotAllowedError')
    return 'Le navigateur refuse l’abonnement : autorise les notifications de projview dans les réglages de l’appareil.';
  if (e?.name === 'AbortError')
    return 'Le service de notifications du navigateur ne répond pas. Réessaie plus tard.';
  return `Abonnement impossible : ${e?.message ?? e}`;
}

/**
 * Active les notifications sur cet appareil : permission (à demander dans
 * un geste de l'utilisateur), abonnement du navigateur, puis enregistrement
 * auprès du serveur. Renvoie l'appareil enregistré.
 * @param {string} publicKey
 * @param {any} prefs réglages initiaux, ou null pour les défauts du serveur
 */
export async function enablePush(publicKey, prefs) {
  const perm = await Notification.requestPermission();
  if (perm !== 'granted')
    throw new Error('Notifications refusées dans les réglages de l’appareil.');
  const reg = await navigator.serviceWorker.ready;
  let sub = await reg.pushManager.getSubscription();
  if (!sub) {
    try {
      sub = await reg.pushManager.subscribe({
        userVisibleOnly: true,
        applicationServerKey: keyBytes(publicKey),
      });
    } catch (e) {
      throw new Error(subscribeError(e), { cause: e });
    }
  }
  const json = sub.toJSON();
  const standalone =
    pushSupport() === 'ok' && !!window.matchMedia?.('(display-mode: standalone)')?.matches;
  const r = await api('/api/push/subscriptions', {
    method: 'POST',
    headers: writeHeaders,
    body: JSON.stringify({
      endpoint: json.endpoint,
      keys: json.keys,
      label: deviceLabel(navigator.userAgent, standalone),
      prefs,
    }),
  });
  saveDevice(r.device.id);
  return r.device;
}

/**
 * Coupe les notifications de cet appareil (abonnement du navigateur et
 * appareil retiré du serveur).
 * @param {number | null} id
 */
export async function disablePush(id) {
  try {
    const reg = await navigator.serviceWorker.ready;
    const sub = await reg.pushManager.getSubscription();
    await sub?.unsubscribe();
  } catch {
    // service worker absent : on retire quand même l'appareil du serveur
  }
  if (id) await removeDevice(id).catch(() => {});
  saveDevice(null);
}

/** @param {number} id @param {string} label @param {any} prefs */
export async function updateDevice(id, label, prefs) {
  const r = await api(`/api/push/subscriptions/${id}`, {
    method: 'PUT',
    headers: writeHeaders,
    body: JSON.stringify({ label, prefs }),
  });
  return r.device;
}

/** @param {number} id */
export function removeDevice(id) {
  return api(`/api/push/subscriptions/${id}`, { method: 'DELETE', headers: writeHeaders });
}

/** @param {number} id */
export function testDevice(id) {
  return api(`/api/push/subscriptions/${id}/test`, { method: 'POST', headers: writeHeaders });
}

/**
 * Met le badge de l'icône au nombre d'actions en attente.
 * @param {number} n
 * @param {any} [nav]
 */
export function setBadge(n, nav = globalThis.navigator) {
  if (!nav || !('setAppBadge' in nav)) return;
  const p = n > 0 ? nav.setAppBadge(n) : nav.clearAppBadge();
  p?.catch?.(() => {});
}

/**
 * Notifications à retirer : celles d'une attente qui n'attend plus (réponse
 * donnée ailleurs). Les autres (fin de tour, erreur…) restent.
 * @param {{ data?: any }[]} notifications
 * @param {Set<string>} waiting identifiants des sessions qui attendent encore
 */
export function staleNotifications(notifications, waiting) {
  return notifications.filter((n) => {
    const d = n.data ?? {};
    if (d.kind !== 'permission' && d.kind !== 'wait') return false;
    return typeof d.session_id === 'string' && !waiting.has(d.session_id);
  });
}

/**
 * Ferme les notifications d'attentes closes (à l'ouverture de l'application).
 * @param {Set<string>} waiting
 */
export async function closeStale(waiting) {
  if (!('serviceWorker' in navigator)) return;
  try {
    const reg = await navigator.serviceWorker.getRegistration();
    if (!reg) return;
    for (const n of staleNotifications(await reg.getNotifications(), waiting)) n.close();
  } catch {
    // sans conséquence : la notification restera dans le centre de notifications
  }
}
