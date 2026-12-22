// Notifications lues et non lues, partagées entre les appareils (phase 12).

/**
 * @typedef {{ session_id: string, kind: string, key: string, created_at: string, read_at?: string,
 *   [k: string]: any }} Notification
 * @typedef {Record<string, Notification>} NotificationMap
 */

/** @type {Record<string, string>} */
const KINDS = {
  permission: 'Permission demandée',
  wait: 'Réponse attendue',
  turn: 'Tour terminé',
  limit: "Limite d'usage atteinte",
  resume: 'Reprise automatique lancée',
  error: 'Session en erreur',
  context: 'Contexte au-delà du seuil',
  pin: 'Trop de PIN incorrects',
  transcript: 'Transcription mal lue',
};

/** @param {string} kind */
export function noteLabel(kind) {
  return KINDS[kind] ?? 'Notification';
}

/** @param {Notification | undefined} n */
export function isUnread(n) {
  return !!n && !n.read_at;
}

/**
 * Ajoute ou remplace la notification d'une session. Une réponse en retard ne
 * remplace pas une notification plus récente, ni n'annule sa lecture.
 * @param {NotificationMap} map
 * @param {Notification} n
 * @returns {NotificationMap}
 */
export function applyNotification(map, n) {
  if (!n?.session_id) return map;
  const cur = map[n.session_id];
  if (cur && cur.created_at > n.created_at) return map;
  if (cur && cur.key === n.key && cur.read_at && !n.read_at) return map;
  return { ...map, [n.session_id]: n };
}

/**
 * « Tout marquer comme lu » : les notifications créées jusqu'à until compris.
 * @param {NotificationMap} map
 * @param {string} until
 * @param {string} readAt
 * @returns {NotificationMap}
 */
export function applyReadUntil(map, until, readAt) {
  /** @type {NotificationMap} */
  const out = {};
  for (const [id, n] of Object.entries(map)) {
    out[id] = isUnread(n) && n.created_at <= until ? { ...n, read_at: readAt } : n;
  }
  return out;
}

/**
 * Notifications non lues, de la plus récente à la plus ancienne.
 * @param {NotificationMap} map
 */
export function unreadList(map) {
  return Object.values(map)
    .filter(isUnread)
    .sort((a, b) => b.created_at.localeCompare(a.created_at));
}

/** Délai après une ouverture ou un geste où la notification est tenue pour vue. */
export const ATTENTION_MS = 15000;

/**
 * La notification d'une page Session ouverte est-elle vue ? Oui si quelqu'un
 * vient d'ouvrir la page ou d'y agir : une page laissée ouverte sur un
 * ordinateur ne doit pas marquer comme lue une alerte destinée au téléphone.
 * @param {Notification | undefined} n
 * @param {number} lastAttention
 * @param {number} now
 */
export function seen(n, lastAttention, now) {
  return isUnread(n) && now - lastAttention <= ATTENTION_MS;
}
