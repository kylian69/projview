import { describe, expect, it } from 'vitest';
import {
  bucketLabel,
  bucketTitle,
  costSeries,
  delta,
  filterParams,
  formatDuration,
  heatLevel,
  parseFilters,
  share,
  statsQuery,
  toolName,
  waitSeries,
} from './stats.js';
import { parseHash, statsHref } from './router.js';

describe('filtres', () => {
  it('lit l’adresse et refuse les valeurs invalides', () => {
    expect(parseFilters('')).toEqual({ period: '30j', project: '', machine: '', agent: '' });
    expect(parseFilters('periode=7j&projet=3&machine=vm')).toEqual({
      period: '7j',
      project: '3',
      machine: 'vm',
      agent: '',
    });
    expect(parseFilters('periode=2j&projet=-1')).toEqual({
      period: '30j',
      project: '',
      machine: '',
      agent: '',
    });
    expect(parseFilters('agent=codex').agent).toBe('codex');
    expect(parseFilters('agent=autre').agent).toBe('');
    expect(parseFilters('projet=none').project).toBe('none');
  });
  it('fait l’aller-retour par le routeur', () => {
    const f = { period: '90j', project: '4', machine: 'mac de K', agent: 'codex' };
    const r = parseHash(statsHref(filterParams(f)));
    expect(r.page).toBe('stats');
    expect(parseFilters(/** @type {any} */ (r).query)).toEqual(f);
    expect(statsHref(filterParams({ period: '30j', project: '', machine: '' }))).toBe('#/stats');
    expect(parseHash('#/stats')).toEqual({ page: 'stats', query: '' });
    expect(parseHash('#/stats/x')).toEqual({ page: 'home' });
  });
  it('calcule la période, aujourd’hui compris', () => {
    const now = new Date(2026, 11, 15, 18, 0);
    expect(statsQuery({ period: '7j', project: '', machine: '' }, now)).toBe(
      'from=2026-12-09&to=2026-12-15',
    );
    expect(statsQuery({ period: '30j', project: '3', machine: 'vm', agent: 'codex' }, now)).toBe(
      'from=2026-11-16&to=2026-12-15&project=3&machine=vm&agent=codex',
    );
    expect(statsQuery({ period: 'tout', project: '', machine: '' }, now)).toBe('');
  });
});

describe('formats', () => {
  it('écrit les durées', () => {
    expect(formatDuration(38.2)).toBe('38 s');
    expect(formatDuration(240)).toBe('4 min');
    expect(formatDuration(21705)).toBe('6 h 02');
    expect(formatDuration(3600 * 30)).toBe('30 h');
    expect(formatDuration(null)).toBe('—');
  });
  it('calcule les écarts', () => {
    expect(delta(120, 100)).toEqual({ pct: 20, dir: 'up', label: '+20 %' });
    expect(delta(50, 100)).toEqual({ pct: -50, dir: 'down', label: '−50 %' });
    expect(delta(100, 100)).toEqual({ pct: 0, dir: 'flat', label: '=' });
    expect(delta(10, 0)).toBeNull();
    expect(delta(10, undefined)).toBeNull();
  });
  it('nomme les intervalles', () => {
    expect(bucketLabel('2026-12-11')).toBe('11 déc.');
    expect(bucketTitle('2026-12-11', 'day')).toBe('Ven. 11 déc.');
    expect(bucketTitle('2026-12-07', 'week')).toBe('Semaine du 7 déc.');
  });
  it('raccourcit les outils MCP', () => {
    expect(toolName('Bash')).toBe('Bash');
    expect(toolName('mcp__claude_ai_Cerveau__lire')).toBe('Cerveau · lire');
    expect(toolName('mcp__plugin_cloudflare_cloudflare__execute')).toBe('cloudflare · execute');
  });
  it('gradue la chaleur et les parts', () => {
    expect(heatLevel(0, 10)).toBe(0);
    expect(heatLevel(1, 100)).toBe(1);
    expect(heatLevel(100, 100)).toBe(4);
    expect(heatLevel(5, 0)).toBe(0);
    expect(share(1, 3)).toBe(33);
    expect(share(1, 0)).toBe(0);
  });
});

describe('séries', () => {
  const st = {
    buckets: ['a', 'b'],
    projects: [
      { name: 'gros', slot: 2, cost_usd: 5, cost_by_bucket: [2, 3] },
      { name: 'petit', slot: 1, cost_usd: 1, cost_by_bucket: [1, 0] },
      { name: 'x', slot: 0, cost_usd: 1, cost_by_bucket: [0.5, 0.5] },
      { name: 'y', slot: 0, cost_usd: 2, cost_by_bucket: [1, 1] },
      { name: 'vide', slot: 3, cost_usd: 0, cost_by_bucket: [0, 0] },
    ],
    waits: [
      { reason: 'permission', seconds: 120, count: 2, median_seconds: 60, by_bucket: [60, 60] },
      { reason: 'input', seconds: 0, count: 0, median_seconds: 0, by_bucket: [0, 0] },
    ],
  };
  it('empile le coût dans l’ordre des couleurs, les petits projets réunis', () => {
    const s = costSeries(st);
    expect(s.map((x) => x.name)).toEqual(['petit', 'gros', 'Autres']);
    expect(s[0].color).toBe('--series-1');
    expect(s[2]).toEqual({ name: 'Autres', color: '--series-other', values: [1.5, 1.5], total: 3 });
  });
  it('garde les motifs d’attente non vides, en minutes', () => {
    const w = waitSeries(st);
    expect(w).toHaveLength(1);
    expect(w[0]).toMatchObject({ name: 'Autorisations', values: [1, 1], count: 2, median: 60 });
  });
});
