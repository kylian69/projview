// Routeur minimal par fragment d'URL (#/, #/session/<id> et #/projet/<id>).

/**
 * @param {string} hash
 * @returns {{ page: 'home' } | { page: 'session', id: string } | { page: 'project', id: number }}
 */
export function parseHash(hash) {
  const path = (hash ?? '').replace(/^#/, '');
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
