// Agents suivis par projview (phase 12) : Claude Code et Codex.

/** Agents, dans l'ordre d'affichage. */
export const AGENTS = [
  { key: 'claude', label: 'Claude Code' },
  { key: 'codex', label: 'Codex' },
];

/**
 * Agent lu dans un filtre ; vide si la valeur est inconnue.
 * @param {string | null | undefined} v
 */
export function parseAgent(v) {
  return AGENTS.some((a) => a.key === v) ? /** @type {string} */ (v) : '';
}

/** @param {string} key */
export function agentLabel(key) {
  return AGENTS.find((a) => a.key === key)?.label ?? key;
}
