// Page Historique (phase 8) : filtres, extraits et regroupement par jour
// (fonctions pures, testées).
import { parseAgent } from './agents.js';

/** Types filtrables, dans l'ordre des pastilles. */
export const KINDS = [
  { key: 'prompt', label: 'Prompts' },
  { key: 'command', label: 'Commandes' },
  { key: 'file', label: 'Fichiers' },
  { key: 'title', label: 'Titres' },
  { key: 'task', label: 'Tâches' },
];

/** Libellé court d'un type d'élément. */
export const KIND_LABEL = /** @type {Record<string, string>} */ ({
  prompt: 'prompt',
  command: 'commande',
  file: 'fichier',
  title: 'titre',
  task: 'tâche',
});

export const HISTORY_PERIODS = [
  { key: '', label: 'Tout' },
  { key: '7j', label: '7 j', days: 7 },
  { key: '30j', label: '30 j', days: 30 },
  { key: '90j', label: '90 j', days: 90 },
];

/**
 * @typedef {{ q: string, kinds: string[], project: string, period: string, agent?: string }} HistoryFilters
 */

/**
 * Filtres lus dans l'adresse (#/historique?q=…&type=prompt,file&projet=3&periode=30j).
 * @param {string} query
 * @returns {HistoryFilters}
 */
export function parseHistoryFilters(query) {
  const p = new URLSearchParams(query ?? '');
  const kinds = (p.get('type') ?? '').split(',').filter((k) => KINDS.some((x) => x.key === k));
  const project = p.get('projet') ?? '';
  const period = p.get('periode') ?? '';
  return {
    q: (p.get('q') ?? '').slice(0, 200),
    kinds: KINDS.map((k) => k.key).filter((k) => kinds.includes(k)),
    project: /^([1-9][0-9]{0,15}|none)$/.test(project) ? project : '',
    period: HISTORY_PERIODS.some((x) => x.key === period) ? period : '',
    agent: parseAgent(p.get('agent')),
  };
}

/**
 * Lien vers l'historique avec ces filtres.
 * @param {Partial<HistoryFilters>} [f]
 */
export function historyHref(f = {}) {
  const p = new URLSearchParams();
  if (f.q?.trim()) p.set('q', f.q);
  if (f.kinds?.length) p.set('type', f.kinds.join(','));
  if (f.project) p.set('projet', f.project);
  if (f.period) p.set('periode', f.period);
  if (f.agent) p.set('agent', f.agent);
  const s = p.toString();
  return s ? `#/historique?${s}` : '#/historique';
}

/** @param {Date} d */
function isoDay(d) {
  const z = (/** @type {number} */ n) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${z(d.getMonth() + 1)}-${z(d.getDate())}`;
}

/**
 * Requête de l'API pour ces filtres.
 * @param {HistoryFilters} f
 * @param {Date} now
 * @param {string} [before] curseur de la page suivante
 */
export function historyQuery(f, now, before = '') {
  const p = new URLSearchParams();
  if (f.q.trim()) p.set('q', f.q.trim());
  if (f.kinds.length) p.set('kind', f.kinds.join(','));
  if (f.project) p.set('project', f.project);
  if (f.agent) p.set('agent', f.agent);
  const per = HISTORY_PERIODS.find((x) => x.key === f.period);
  if (per?.days) {
    p.set(
      'from',
      isoDay(new Date(now.getFullYear(), now.getMonth(), now.getDate() - (per.days - 1))),
    );
  }
  if (before) p.set('before', before);
  return p.toString();
}

/**
 * Découpe un extrait : les passages trouvés sont entre \x02 et \x03.
 * @param {string} snippet
 * @returns {{ text: string, hit: boolean }[]}
 */
export function splitSnippet(snippet) {
  /** @type {{ text: string, hit: boolean }[]} */
  const out = [];
  let hit = false;
  let buf = '';
  for (const ch of snippet ?? '') {
    if (ch === '\x02' || ch === '\x03') {
      if (buf) out.push({ text: buf, hit });
      buf = '';
      hit = ch === '\x02';
      continue;
    }
    buf += ch === '\n' ? ' ' : ch;
  }
  if (buf) out.push({ text: buf, hit });
  return out;
}

const dayFmt = new Intl.DateTimeFormat('fr-FR', { weekday: 'long', day: 'numeric', month: 'long' });
const yearFmt = new Intl.DateTimeFormat('fr-FR', {
  weekday: 'long',
  day: 'numeric',
  month: 'long',
  year: 'numeric',
});

/**
 * Regroupe les sessions par jour (heure locale) de leur date de tri `at`,
 * dans l'ordre reçu.
 * @template {{ at: string }} T
 * @param {T[]} sessions
 * @param {Date} now
 * @returns {{ day: string, label: string, sessions: T[] }[]}
 */
export function groupByDay(sessions, now) {
  /** @type {{ day: string, label: string, sessions: T[] }[]} */
  const out = [];
  const today = isoDay(now);
  const yesterday = isoDay(new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1));
  for (const s of sessions) {
    const d = new Date(s.at);
    const day = isoDay(d);
    let g = out[out.length - 1];
    if (!g || g.day !== day) {
      let label =
        day === today
          ? "Aujourd'hui"
          : day === yesterday
            ? 'Hier'
            : (d.getFullYear() === now.getFullYear() ? dayFmt : yearFmt).format(d);
      label = label.charAt(0).toUpperCase() + label.slice(1);
      g = { day, label, sessions: [] };
      out.push(g);
    }
    g.sessions.push(s);
  }
  return out;
}
