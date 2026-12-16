// Routeur minimal par fragment d'URL (#/, #/session/<id>, #/projet/<id>, #/stats, #/historique et #/reglages).

/**
 * @param {string} hash
 * @returns {{ page: 'home' } | { page: 'settings' } | { page: 'session', id: string } | { page: 'project', id: number } | { page: 'stats', query: string } | { page: 'history', query: string }}
 */
export function parseHash(hash) {
  const path = (hash ?? '').replace(/^#/, '');
  if (/^\/reglages\/?$/.test(path)) return { page: 'settings' };
  const st = path.match(/^\/stats\/?(?:\?(.*))?$/);
  if (st) return { page: 'stats', query: st[1] ?? '' };
  const hi = path.match(/^\/historique\/?(?:\?(.*))?$/);
  if (hi) return { page: 'history', query: hi[1] ?? '' };
  const p = path.match(/^\/projet\/([1-9][0-9]{0,15})\/?$/);
  if (p) return { page: 'project', id: Number(p[1]) };
  const m = path.match(/^\/session\/([^/?#]+)\/?$/);
  if (m) {
    try {
      return { page: 'session', id: decodeURIComponent(m[1]) };
    } catch {
      return { page: 'home' };
    }
  }
  return { page: 'home' };
}

/** @param {string} id */
export function sessionHref(id) {
  return `#/session/${encodeURIComponent(id)}`;
}

/** @param {number} id */
export function projectHref(id) {
  return `#/projet/${id}`;
}

export const settingsHref = '#/reglages';

/**
 * Lien vers les statistiques, filtres compris (période, projet, machine).
 * @param {Record<string, string | number | undefined | null>} [params]
 */
export function statsHref(params = {}) {
  const q = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) if (v != null && v !== '') q.set(k, String(v));
  const s = q.toString();
  return s ? `#/stats?${s}` : '#/stats';
}
