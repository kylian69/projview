import { describe, expect, it } from 'vitest';
import {
  activeSessionsOf,
  activityBins,
  activityClass,
  activityLegend,
  activityStep,
  groupSections,
  languageShares,
  packRows,
  prepareTimeline,
  progressCurve,
  progressPct,
  repoTree,
  splitProjects,
  stackOf,
  timelineRows,
} from './projects.js';

const NOW = Date.parse('2026-12-11T12:00:00Z');
const iso = (/** @type {number} */ minAgo) => new Date(NOW - minAgo * 60000).toISOString();

describe('projets', () => {
  it('lit la stack', () => {
    expect(stackOf(['Go', 'Svelte'])).toEqual(['Go', 'Svelte']);
    expect(stackOf('["Go"]')).toEqual(['Go']);
    expect(stackOf(null)).toEqual([]);
    expect(stackOf('pas du json')).toEqual([]);
    expect(stackOf([1, 'Go'])).toEqual(['Go']);
  });

  it('calcule l’avancement', () => {
    expect(progressPct(0, 0)).toBeNull();
    expect(progressPct(50, 61)).toBe(82);
    expect(progressPct(70, 61)).toBe(100);
  });

  it('sépare et trie les projets avec l’activité en direct', () => {
    const projects = [
      { id: 1, name: 'a', registered: true, last_activity_at: iso(120), checked: 0, total: 0 },
      { id: 2, name: 'b', registered: true, last_activity_at: iso(60), checked: 0, total: 0 },
      { id: 3, name: 'c', registered: false, last_activity_at: iso(10), checked: 0, total: 0 },
    ];
    const sessions = [
      { id: 's1', project_id: 1, state: 'working', last_event_at: iso(1) },
      { id: 's2', project_id: 1, state: 'closed', last_event_at: iso(2) },
      { id: 's3', project_id: 2, state: 'idle', last_event_at: iso(45) }, // silencieuse
    ];
    const { registered, others } = splitProjects(projects, sessions, NOW);
    expect(registered.map((p) => p.id)).toEqual([1, 2]);
    expect(registered[0].active).toBe(1);
    expect(registered[0].last_activity_at).toBe(iso(1));
    expect(registered[1].active).toBe(0);
    expect(others.map((p) => p.id)).toEqual([3]);
    expect(activeSessionsOf(sessions, 1, NOW).map((s) => s.id)).toEqual(['s1']);
  });

  it('résume les langages avec « Autres »', () => {
    const langs = [
      { name: 'Go', files: 50 },
      { name: 'YAML', files: 20 },
      { name: 'Shell', files: 10 },
      { name: 'Python', files: 8 },
      { name: 'HCL', files: 7 },
      { name: 'Svelte', files: 5 },
    ];
    const out = languageShares(langs, 5);
    expect(out.map((l) => l.name)).toEqual(['Go', 'YAML', 'Shell', 'Python', 'Autres']);
    expect(out[4]).toMatchObject({ files: 12, other: true });
    expect(out.reduce((s, l) => s + l.pct, 0)).toBeCloseTo(100);
    expect(languageShares(langs.slice(0, 5), 5).some((l) => l.other)).toBe(false);
    expect(languageShares([])).toEqual([]);
  });

  it('regroupe les cases par fichier', () => {
    const g = groupSections([
      { file: 'PLAN.md', title: 'Phase 1', done: 3, total: 3 },
      { file: 'PLAN.md', title: 'Phase 2', done: 1, total: 4, items: [{ text: 'x' }] },
      { file: 'docs/a.md', done: 0, total: 2 },
    ]);
    expect(g.map((f) => [f.file, f.done, f.total, f.sections.length])).toEqual([
      ['PLAN.md', 4, 7, 2],
      ['docs/a.md', 0, 2, 1],
    ]);
    expect(g[1].sections[0].items).toEqual([]);
  });

  it('trace l’avancement d’une racine sans répétitions', () => {
    const root = { machine: 'm', path: '/r' };
    const pts = [
      { ts: iso(30), machine: 'm', root: '/r', checked: 1, total: 4 },
      { ts: iso(20), machine: 'm', root: '/r', checked: 1, total: 4 },
      { ts: iso(25), machine: 'autre', root: '/r', checked: 4, total: 4 },
      { ts: iso(10), machine: 'm', root: '/r', checked: 3, total: 4 },
    ];
    expect(progressCurve(pts, root)).toEqual([
      [NOW - 30 * 60000, 25],
      [NOW - 10 * 60000, 75],
    ]);
    expect(progressCurve(pts.slice(0, 2), root)).toEqual([]);
    expect(progressCurve(pts, undefined)).toEqual([]);
  });

  it('prépare la frise', () => {
    const tl = prepareTimeline(
      {
        commits: [
          { hash: 'b', ts: iso(30), subject: 'deux', session_id: 'inconnue' },
          { hash: 'a', ts: iso(90), subject: 'un', files: 3, session_id: 's2' },
          { hash: 'x', ts: 'pas une date', subject: '?' },
        ],
        sessions: [
          { id: 's1', title: 'T', start: iso(120), end: iso(100), state: 'closed', cost_usd: 1 },
          { id: 's2', start: iso(110), end: iso(110), state: 'closed' },
          { id: 's3', start: iso(20), end: iso(5), state: 'working' },
        ],
      },
      NOW,
    );
    expect(tl.commits.map((c) => c.hash)).toEqual(['a', 'b']);
    expect(tl.sessions.map((s) => [s.id, s.row])).toEqual([
      ['s1', 0],
      ['s2', 1],
      ['s3', 0],
    ]);
    // Une session sans durée garde une largeur minimale ; une session en cours va jusqu'à maintenant.
    expect(tl.sessions[1].end - tl.sessions[1].start).toBe(60_000);
    expect(tl.sessions[2]).toMatchObject({ open: true, end: NOW });
    expect(tl.rows).toBe(2);
    // Lien du commit « a » vers la rangée de s2 ; « b » pointe une session absente de la frise.
    expect(tl.links).toEqual([{ t: NOW - 90 * 60000, row: 1 }]);
    expect(tl.min).toBe(NOW - 120 * 60000);
    expect(tl.max).toBe(NOW);

    const rows = timelineRows(tl, 3);
    expect(rows.map((r) => r.key)).toEqual(['ss3', 'cb', 'ca']);
    expect(timelineRows(prepareTimeline(null, NOW))).toEqual([]);
  });

  it('limite les rangées de sessions qui se chevauchent', () => {
    const s = [0, 1, 2, 3, 4].map((i) => ({ start: i, end: 100 }));
    expect(packRows(s)).toBe(3);
    expect(s.map((x) => x.row)).toEqual([0, 1, 2, 2, 2]);
  });

  it('classe l’activité sur une seule teinte', () => {
    expect(activityBins(0)).toEqual([]);
    expect(activityBins(2)).toEqual([1, 2]);
    expect(activityBins(40)).toEqual([10, 20, 30, 40]);
    const bins = activityBins(40);
    expect([0, 1, 10, 11, 40, 99].map((r) => activityClass(r, bins))).toEqual([0, 1, 1, 2, 4, 4]);
    // Peu de classes : les teintes foncées restent pour l'activité la plus forte.
    expect(activityStep(2, [1, 2])).toBe(4);
    expect(activityStep(0, [1, 2])).toBe(0);
    expect(activityLegend([1, 2])).toEqual([
      { step: 0, label: 'aucune' },
      { step: 3, label: '1' },
      { step: 4, label: '2' },
    ]);
    expect(activityLegend(bins).map((l) => l.label)).toEqual([
      'aucune',
      '1–10',
      '11–20',
      '21–30',
      '31–40',
    ]);
  });

  it('construit l’arbre du dépôt', () => {
    const { children, maxRecent } = repoTree([
      { path: 'web/src/lib', files: 10, recent: 4 },
      { path: 'web', files: 2, recent: 0 },
      { path: 'server', files: 5, recent: 1 },
      { path: '', files: 3, recent: 2 },
    ]);
    expect(children.map((c) => [c.name, c.value, c.recent])).toEqual([
      ['web', 12, 4],
      ['server', 5, 1],
      ['(fichiers)', 3, 2],
    ]);
    const web = children[0];
    expect(web.children.map((/** @type {any} */ c) => c.name)).toEqual(['src', '(fichiers)']);
    expect(web.children[0].children[0]).toMatchObject({ name: 'lib', path: 'web/src/lib' });
    expect(maxRecent).toBe(4);

    // Dépôt sans sous-dossier : une seule case pour la racine.
    expect(repoTree([{ path: '', files: 4 }]).children).toMatchObject([
      { name: '(racine)', value: 4 },
    ]);
    expect(repoTree(undefined).children).toEqual([]);
  });
});
