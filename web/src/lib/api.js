// Appels à l'API de lecture (cookie de connexion envoyé automatiquement).

export class AuthError extends Error {
  constructor() {
    super('connexion requise');
    this.name = 'AuthError';
  }
}

/**
 * @param {string} path
 * @param {RequestInit} [init]
 * @param {typeof fetch} [fetcher]
 */
export async function api(path, init = {}, fetcher = fetch) {
  const res = await fetcher(path, { credentials: 'same-origin', ...init });
  if (res.status === 401) throw new AuthError();
  const body = await res.json().catch(() => ({}));
  if (!res.ok) throw new ApiError(body.error ?? `HTTP ${res.status}`, res.status, body);
  return body;
}

/** Erreur du serveur, avec son statut et son corps (par ex. code d'erreur du PIN). */
export class ApiError extends Error {
  /**
   * @param {string} message
   * @param {number} status
   * @param {any} body
   */
  constructor(message, status, body) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.body = body;
  }
}

/**
 * @param {string} token
 * @param {typeof fetch} [fetcher]
 * @returns {Promise<boolean>}
 */
export async function login(token, fetcher = fetch) {
  const res = await fetcher('/api/login', {
    method: 'POST',
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ token }),
  });
  return res.ok;
}

/** @param {typeof fetch} [fetcher] */
export async function logout(fetcher = fetch) {
  await fetcher('/api/logout', { method: 'POST', credentials: 'same-origin' });
}

/**
 * Annule (enabled = false) ou rétablit la reprise automatique d'une session
 * en pause (D32) ; même autorisation que l'épingle (D29). Renvoie la session.
 * @param {string} id
 * @param {boolean} enabled
 * @param {typeof fetch} [fetcher]
 */
export async function setAutoresume(id, enabled, fetcher = fetch) {
  const r = await api(
    `/api/sessions/${encodeURIComponent(id)}/autoresume`,
    { method: enabled ? 'PUT' : 'DELETE', headers: { 'X-Projview': '1' } },
    fetcher,
  );
  return r.session;
}

/**
 * Épingle ou désépingle une session ; renvoie la session à jour.
 * @param {string} id
 * @param {boolean} pinned
 * @param {typeof fetch} [fetcher]
 */
export async function setPin(id, pinned, fetcher = fetch) {
  const r = await api(
    `/api/sessions/${encodeURIComponent(id)}/pin`,
    { method: pinned ? 'PUT' : 'DELETE', headers: { 'X-Projview': '1' } },
    fetcher,
  );
  return r.session;
}

/**
 * Marque comme lue la notification vue (key) d'une conversation ; renvoie la
 * notification actuelle, qui peut être plus récente et non lue.
 * @param {string} sessionId
 * @param {string} key
 * @param {typeof fetch} [fetcher]
 */
export async function readNotification(sessionId, key, fetcher = fetch) {
  const r = await api(
    `/api/notifications/${encodeURIComponent(sessionId)}/read`,
    {
      method: 'PUT',
      headers: { 'X-Projview': '1', 'Content-Type': 'application/json' },
      body: JSON.stringify({ key }),
    },
    fetcher,
  );
  return r.notification;
}

/**
 * Marque comme lues les notifications créées jusqu'à until compris.
 * @param {string} until
 * @param {typeof fetch} [fetcher]
 */
export async function readNotifications(until, fetcher = fetch) {
  return api(
    '/api/notifications/read',
    {
      method: 'PUT',
      headers: { 'X-Projview': '1', 'Content-Type': 'application/json' },
      body: JSON.stringify({ until }),
    },
    fetcher,
  );
}

/**
 * Répond à une demande d'autorisation (D36) ; même autorisation que
 * l'épingle (D29). Autoriser exige le PIN, refuser non (D40). Renvoie la
 * demande à jour.
 * @param {string} id
 * @param {'allow' | 'deny'} decision
 * @param {string} [pin]
 * @param {typeof fetch} [fetcher]
 */
export async function answerPermission(id, decision, pin = '', fetcher = fetch) {
  const r = await api(
    `/api/permissions/${encodeURIComponent(id)}`,
    {
      method: 'PUT',
      headers: { 'X-Projview': '1', 'Content-Type': 'application/json' },
      body: JSON.stringify(decision === 'allow' ? { decision, pin } : { decision }),
    },
    fetcher,
  );
  return r.permission;
}

/**
 * Active ou coupe la réponse aux autorisations pour un projet (D36).
 * @param {number} projectId
 * @param {boolean} on
 * @param {typeof fetch} [fetcher]
 */
export async function setRemotePermissions(projectId, on, fetcher = fetch) {
  return api(
    `/api/projects/${projectId}/remote-permissions`,
    { method: on ? 'PUT' : 'DELETE', headers: { 'X-Projview': '1' } },
    fetcher,
  );
}
