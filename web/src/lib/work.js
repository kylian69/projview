// Fichiers et commits d'une session (phase 10, F2 et F4).

/** @param {string} hash */
export function shortHash(hash) {
  return (hash ?? '').slice(0, 7);
}

/**
 * Coût de la session réparti sur ses commits ; null si inconnu (Codex,
 * tarif absent) ou sans commit.
 * @param {any} session
 * @param {number} n
 */
export function costPerCommit(session, n) {
  if (!session || n <= 0) return null;
  const cost = Number(session.cost_usd);
  if (!Number.isFinite(cost) || cost <= 0) return null;
  return cost / n;
}
