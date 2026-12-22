// Page Statistiques (phase 7) : filtres, formats et préparation des graphiques
// (fonctions pures, testées).
import { parseAgent } from './agents.js';

/** Périodes proposées ; days absent : depuis la première donnée. */
export const PERIODS = /** @type {const} */ ([
  { key: '7j', label: '7 j', days: 7 },
  { key: '30j', label: '30 j', days: 30 },
  { key: '90j', label: '90 j', days: 90 },
  { key: '12m', label: '12 mois', days: 365 },
  { key: 'tout', label: 'Tout' },
]);

export const DEFAULT_PERIOD = '30j';

/** Motifs d'attente comptés (même ordre que le serveur), couleur fixe. */
export const WAIT_REASONS = [
  { key: 'permission', label: 'Autorisations', color: '--series-1' },
  { key: 'input', label: 'Questions', color: '--series-2' },
  { key: 'elicitation', label: 'Formulaires', color: '--series-3' },
];

/** Couleurs des projets : slot 1 à 4, 0 = autres. */
export const SLOT_COLORS = [
  '--series-other',
  '--series-1',
  '--series-2',
  '--series-3',
  '--series-4',
];

/** @param {Date} d */
function isoDay(d) {
  const p = (/** @type {number} */ n) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
}

/**
 * Filtres lus dans l'adresse (#/stats?periode=30j&projet=3&machine=vm).
 * @param {string} query
 * @returns {{ period: string, project: string, machine: string, agent?: string }}
 */
export function parseFilters(query) {
  const q = new URLSearchParams(query ?? '');
  const period = q.get('periode') ?? '';
  const project = q.get('projet') ?? '';
  return {
    period: PERIODS.some((p) => p.key === period) ? period : DEFAULT_PERIOD,
    project: /^([1-9][0-9]{0,15}|none)$/.test(project) ? project : '',
    machine: (q.get('machine') ?? '').slice(0, 128),
    agent: parseAgent(q.get('agent')),
  };
}

/**
 * Paramètres de l'adresse pour des filtres (les valeurs par défaut sont omises).
 * @param {{ period: string, project: string, machine: string, agent?: string }} f
 */
export function filterParams(f) {
  return {
    periode: f.period === DEFAULT_PERIOD ? '' : f.period,
    projet: f.project,
    machine: f.machine,
    agent: f.agent ?? '',
  };
}

/**
 * Requête de l'API pour des filtres, jours comptés jusqu'à aujourd'hui compris.
 * @param {{ period: string, project: string, machine: string, agent?: string }} f
 * @param {Date} now
 */
export function statsQuery(f, now) {
  const q = new URLSearchParams();
  const p = PERIODS.find((x) => x.key === f.period);
  if (p && 'days' in p && p.days) {
    const from = new Date(now.getFullYear(), now.getMonth(), now.getDate() - (p.days - 1));
    q.set('from', isoDay(from));
    q.set('to', isoDay(now));
  }
  if (f.project) q.set('project', f.project);
  if (f.machine) q.set('machine', f.machine);
  if (f.agent) q.set('agent', f.agent);
  return q.toString();
}

/**
 * Durée lisible : 38 s, 4 min, 2 h 05, 31 h.
 * @param {number | null | undefined} s secondes
 */
export function formatDuration(s) {
  if (s == null || !Number.isFinite(s)) return '—';
  if (s < 60) return `${Math.round(s)} s`;
  const min = Math.round(s / 60);
  if (min < 60) return `${min} min`;
  const h = Math.floor(min / 60);
  const m = min % 60;
  if (h >= 24) return `${Math.round(s / 3600)} h`;
  return `${h} h ${String(m).padStart(2, '0')}`;
}

/**
 * Écart avec la période précédente. null si la période précédente est vide.
 * @param {number} cur
 * @param {number | null | undefined} prev
 * @returns {{ pct: number, dir: 'up' | 'down' | 'flat', label: string } | null}
 */
export function delta(cur, prev) {
  if (prev == null || !Number.isFinite(prev) || prev <= 0 || !Number.isFinite(cur)) return null;
  const pct = Math.round(((cur - prev) / prev) * 100);
  if (pct === 0) return { pct, dir: 'flat', label: '=' };
  return { pct, dir: pct > 0 ? 'up' : 'down', label: `${pct > 0 ? '+' : '−'}${Math.abs(pct)} %` };
}

const dayFmt = new Intl.DateTimeFormat('fr-FR', { day: 'numeric', month: 'short' });
const longFmt = new Intl.DateTimeFormat('fr-FR', {
  weekday: 'short',
  day: 'numeric',
  month: 'short',
});

/** @param {string} key AAAA-MM-JJ */
function parseDay(key) {
  const [y, m, d] = key.split('-').map(Number);
  return new Date(y, m - 1, d);
}

/**
 * Libellé court d'un intervalle de l'axe : « 11 déc. » ou « 1 déc. » (semaine).
 * @param {string} key
 */
export function bucketLabel(key) {
  return dayFmt.format(parseDay(key));
}

/**
 * Libellé long (info-bulle, tableau).
 * @param {string} key
 * @param {'day' | 'week'} bucket
 */
export function bucketTitle(key, bucket) {
  if (bucket === 'week') return `Semaine du ${dayFmt.format(parseDay(key))}`;
  const s = longFmt.format(parseDay(key));
  return s.charAt(0).toUpperCase() + s.slice(1);
}

/**
 * Séries empilées du coût : une par projet coloré, les autres réunis.
 * @param {{ projects: any[], buckets: string[] }} st
 * @returns {{ name: string, color: string, values: number[], total: number }[]}
 */
export function costSeries(st) {
  const n = st.buckets.length;
  /** @type {{ name: string, color: string, values: number[], total: number, slot: number }[]} */
  const out = [];
  /** @type {{ name: string, color: string, values: number[], total: number, slot: number } | null} */
  let other = null;
  for (const p of st.projects) {
    if (!(p.cost_usd > 0)) continue;
    if (p.slot > 0) {
      out.push({
        name: p.name,
        color: SLOT_COLORS[p.slot],
        values: p.cost_by_bucket.slice(),
        total: p.cost_usd,
        slot: p.slot,
      });
      continue;
    }
    other ??= {
      name: 'Autres',
      color: SLOT_COLORS[0],
      values: Array(n).fill(0),
      total: 0,
      slot: 9,
    };
    p.cost_by_bucket.forEach((/** @type {number} */ v, /** @type {number} */ i) => {
      if (other) other.values[i] += v;
    });
    other.total += p.cost_usd;
  }
  if (other) out.push(other);
  // Ordre fixe des couleurs (pas du classement) : l'empilement ne bouge pas d'un filtre à l'autre.
  out.sort((a, b) => a.slot - b.slot);
  return out.map(({ name, color, values, total }) => ({ name, color, values, total }));
}

/**
 * Séries empilées des attentes par motif (en minutes), motifs vides omis.
 * @param {{ waits: any[] }} st
 */
export function waitSeries(st) {
  return WAIT_REASONS.flatMap((r) => {
    const w = st.waits.find((x) => x.reason === r.key);
    if (!w || !(w.seconds > 0)) return [];
    return [
      {
        name: r.label,
        color: r.color,
        values: w.by_bucket.map((/** @type {number} */ s) => s / 60),
        total: w.seconds,
        count: w.count,
        median: w.median_seconds,
      },
    ];
  });
}

/**
 * Niveau de la carte de chaleur (0 : rien, 1 à 4 : quartiles du maximum).
 * @param {number} n
 * @param {number} max
 */
export function heatLevel(n, max) {
  if (!(n > 0) || !(max > 0)) return 0;
  return Math.min(4, Math.max(1, Math.ceil((n / max) * 4)));
}

/** Jours de la carte de chaleur, du lundi au dimanche. */
export const WEEKDAYS = ['lun.', 'mar.', 'mer.', 'jeu.', 'ven.', 'sam.', 'dim.'];

/**
 * Part en % arrondie (0 si total nul).
 * @param {number} v
 * @param {number} total
 */
export function share(v, total) {
  if (!(total > 0) || !Number.isFinite(v)) return 0;
  return Math.round((v / total) * 100);
}

/**
 * Nom court d'un outil : « Cerveau · lire » pour mcp__claude_ai_Cerveau__lire.
 * @param {string} tool
 */
export function toolName(tool) {
  const m = /^mcp__(.+?)__(.+)$/.exec(tool ?? '');
  if (!m) return tool;
  const server = m[1].replace(/^claude_ai_/, '').replace(/^plugin_[^_]+_/, '');
  return `${server} · ${m[2]}`;
}
