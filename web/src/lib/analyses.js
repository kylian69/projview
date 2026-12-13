// Analyses d'un projet par claude -p (D33) : libellés et comparaison avec
// l'analyse précédente. Fonctions pures.

/** @typedef {{ title: string, status: 'done' | 'in_progress' | 'todo', evidence?: string }} Milestone */
/** @typedef {{ phase: string, summary: string, progress_pct: number, milestones: Milestone[], risks: string[], next_steps: string[] }} Result */
/** @typedef {{ id: number, created_at: string, model?: string, trigger: string, cost_usd: number, duration_ms: number, result: Result }} Analysis */

export const STATUS = {
  done: { label: 'Fait', icon: '✓' },
  in_progress: { label: 'En cours', icon: '◐' },
  todo: { label: 'À faire', icon: '○' },
};

/** @param {string} s */
export function statusInfo(s) {
  return STATUS[/** @type {keyof typeof STATUS} */ (s)] ?? STATUS.todo;
}

/** @param {string} iso */
export function shortDate(iso) {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  return d.toLocaleDateString('fr-FR', { day: '2-digit', month: '2-digit' });
}

/** @param {string} t */
const norm = (t) => t.trim().toLowerCase().replace(/\s+/g, ' ');

/**
 * Compare une analyse à la précédente : écart d'avancement, changement de
 * phase, jalons terminés, commencés, nouveaux ou retirés.
 * @param {Analysis | undefined} cur
 * @param {Analysis | undefined} prev
 */
export function compare(cur, prev) {
  if (!cur || !prev) return null;
  const before = new Map(prev.result.milestones.map((m) => [norm(m.title), m]));
  const now = new Map(cur.result.milestones.map((m) => [norm(m.title), m]));
  /** @type {string[]} */ const finished = [];
  /** @type {string[]} */ const started = [];
  /** @type {string[]} */ const added = [];
  for (const [k, m] of now) {
    const p = before.get(k);
    if (!p) added.push(m.title);
    else if (m.status === 'done' && p.status !== 'done') finished.push(m.title);
    else if (m.status === 'in_progress' && p.status === 'todo') started.push(m.title);
  }
  const removed = [...before].filter(([k]) => !now.has(k)).map(([, m]) => m.title);
  const delta = Math.round(cur.result.progress_pct - prev.result.progress_pct);
  return {
    since: shortDate(prev.created_at),
    delta,
    deltaLabel: `${delta > 0 ? '+' : delta < 0 ? '−' : '±'}${Math.abs(delta)} point${Math.abs(delta) > 1 ? 's' : ''}`,
    phaseChanged: norm(cur.result.phase) !== norm(prev.result.phase),
    prevPhase: prev.result.phase,
    finished,
    started,
    added,
    removed,
  };
}

/**
 * Liste courte : les n premiers éléments, puis « et N autres ».
 * @param {string[]} list
 * @param {number} [n]
 */
export function few(list, n = 3) {
  if (list.length <= n + 1) return list.join(' · ');
  return `${list.slice(0, n).join(' · ')} et ${list.length - n} autres`;
}

/**
 * Nombre de jalons par état.
 * @param {Milestone[]} list
 */
export function countByStatus(list) {
  const out = { done: 0, in_progress: 0, todo: 0 };
  for (const m of list) if (m.status in out) out[m.status]++;
  return out;
}
