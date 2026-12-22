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

/**
 * Patch de Codex à relire, ou null : fichiers touchés et lignes, avec leur
 * nature pour la couleur.
 * @param {any} p
 * @returns {{ files: string[], lines: { text: string, kind: '' | 'add' | 'del' | 'head' }[] } | null}
 */
export function requestPatch(p) {
  let input;
  try {
    input = JSON.parse(p.tool_input || '{}');
  } catch {
    return null;
  }
  if (!Array.isArray(input?.patch)) return null;
  const lines = input.patch
    .join('')
    .split('\n')
    .map((/** @type {string} */ text) => ({ text, kind: lineKind(text) }));
  return { files: Array.isArray(input.files) ? input.files : [], lines };
}

/** @param {string} line @returns {'' | 'add' | 'del' | 'head'} */
function lineKind(line) {
  if (line.startsWith('+')) return 'add';
  if (line.startsWith('-')) return 'del';
  return line.startsWith('*** ') || line.startsWith('@@') ? 'head' : '';
}

/**
 * Le texte saisi est-il un PIN complet (6 chiffres, D40) ?
 * @param {string} pin
 */
export function pinComplete(pin) {
  return /^[0-9]{6}$/.test(pin);
}

/**
 * Message à afficher pour une erreur de PIN renvoyée par le serveur, ou ''
 * si l'erreur ne concerne pas le PIN.
 * @param {any} body corps de la réponse d'erreur
 */
export function pinErrorText(body) {
  switch (body?.code) {
    case 'pin_invalid': {
      const n = Number(body.remaining) || 0;
      return `PIN incorrect : encore ${n}\u00a0essai${n > 1 ? 's' : ''} avant le blocage.`;
    }
    case 'pin_locked': {
      const until = new Date(body.locked_until);
      const at = Number.isNaN(until.getTime())
        ? ''
        : ` jusqu'à ${until.toLocaleTimeString('fr-FR', { hour: '2-digit', minute: '2-digit' })}`;
      return `Trop d'erreurs de PIN : autorisations bloquées${at}. Réponds dans le terminal, ou refuse.`;
    }
    case 'pin_unconfigured':
      return "Aucun PIN n'est configuré sur le serveur : autoriser depuis projview est impossible.";
    default:
      return '';
  }
}

/** @param {string} id */
export function isCodex(id) {
  return id?.startsWith('codex-') ?? false;
}
