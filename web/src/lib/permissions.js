// Demandes d'autorisation transmises par « projview permission » (D36).

/**
 * Met à jour la table session → demande en attente avec une demande reçue
 * (liste initiale ou flux). Une demande close retire celle de sa session si
 * c'est la même.
 * @param {Record<string, any>} map
 * @param {any} p
 * @returns {Record<string, any>}
 */
export function applyPermission(map, p) {
  if (!p?.id || !p.session_id) return map;
  const cur = map[p.session_id];
  if (p.status === 'pending') {
    if (cur && cur.created_at > p.created_at) return map;
    return { ...map, [p.session_id]: p };
  }
  if (cur?.id !== p.id) return map;
  const next = { ...map };
  delete next[p.session_id];
  return next;
}

/**
 * Demande encore ouverte pour une session, ou null (expirée côté navigateur).
 * @param {Record<string, any>} map
 * @param {string} sessionId
 * @param {number} now
 */
export function pendingFor(map, sessionId, now) {
  const p = map[sessionId];
  if (!p || Date.parse(p.expires_at) <= now) return null;
  return p;
}

/**
 * Temps restant avant que la boîte de dialogue reprenne seule la main.
 * @param {any} p
 * @param {number} now
 */
export function remainingLabel(p, now) {
  const s = Math.max(0, Math.round((Date.parse(p.expires_at) - now) / 1000));
  if (s < 60) return `${s}\u00a0s`;
  return `${Math.floor(s / 60)}\u00a0min${s % 60 ? `\u00a0${String(s % 60).padStart(2, '0')}` : ''}`;
}

/**
 * Commande à afficher : la commande Bash, le chemin d'un fichier, sinon le
 * résumé du serveur.
 * @param {any} p
 */
export function requestText(p) {
  try {
    const input = JSON.parse(p.tool_input || '{}');
    if (typeof input.command === 'string') return input.command;
    if (typeof input.file_path === 'string') return input.file_path;
    if (typeof input.url === 'string') return input.url;
  } catch {
    // entrée tronquée : résumé
  }
  return p.summary || '';
}
