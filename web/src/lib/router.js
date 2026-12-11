// Routeur minimal par fragment d'URL (#/ et #/session/<id>).

/**
 * @param {string} hash
 * @returns {{ page: 'home' } | { page: 'session', id: string }}
 */
export function parseHash(hash) {
  const path = (hash ?? '').replace(/^#/, '');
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
