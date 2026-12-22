import { describe, expect, it } from 'vitest';
import {
  groupByDay,
  historyHref,
  historyQuery,
  parseHistoryFilters,
  splitSnippet,
} from './history.js';
import { parseHash } from './router.js';

describe('filtres de l’historique', () => {
  it('lit l’adresse et refuse les valeurs invalides', () => {
    expect(parseHistoryFilters('')).toEqual({
      q: '',
      kinds: [],
      project: '',
      period: '',
      agent: '',
    });
    expect(parseHistoryFilters('q=d%C3%A9ployer&type=file,prompt,x&projet=3&periode=30j')).toEqual({
      q: 'déployer',
      kinds: ['prompt', 'file'],
      project: '3',
      period: '30j',
      agent: '',
    });
    expect(parseHistoryFilters('projet=abc&periode=2j')).toMatchObject({ project: '', period: '' });
  });
  it('fait l’aller-retour par le routeur', () => {
    const f = {
      q: 'git push & co',
      kinds: ['command'],
      project: 'none',
      period: '7j',
      agent: 'claude',
    };
    const r = parseHash(historyHref(f));
    expect(r.page).toBe('history');
    expect(parseHistoryFilters(/** @type {any} */ (r).query)).toEqual(f);
    expect(historyHref()).toBe('#/historique');
    expect(parseHash('#/historique')).toEqual({ page: 'history', query: '' });
  });
  it('construit la requête de l’API', () => {
    const now = new Date(2026, 11, 16, 9);
    expect(historyQuery({ q: ' stats.js ', kinds: [], project: '', period: '' }, now)).toBe(
      'q=stats.js',
    );
    expect(
      historyQuery(
        { q: '', kinds: ['prompt', 'file'], project: '3', period: '7j', agent: 'codex' },
        now,
        'c|1',
      ),
    ).toBe('kind=prompt%2Cfile&project=3&agent=codex&from=2026-12-10&before=c%7C1');
  });
});

describe('extraits et jours', () => {
  it('découpe les passages trouvés', () => {
    expect(splitSnippet('…le \x02Déployer\x03 du\nserveur')).toEqual([
      { text: '…le ', hit: false },
      { text: 'Déployer', hit: true },
      { text: ' du serveur', hit: false },
    ]);
    expect(splitSnippet('<b>pas du HTML</b>')).toEqual([
      { text: '<b>pas du HTML</b>', hit: false },
    ]);
    expect(splitSnippet('')).toEqual([]);
  });
  it('regroupe par jour local', () => {
    const now = new Date(2026, 11, 16, 9);
    const at = (/** @type {number} */ d, /** @type {number} */ h) =>
      new Date(2026, 11, d, h).toISOString();
    const g = groupByDay(
      [{ at: at(16, 8) }, { at: at(15, 23) }, { at: at(15, 1) }, { at: at(11, 10) }],
      now,
    );
    expect(g.map((x) => [x.label, x.sessions.length])).toEqual([
      ["Aujourd'hui", 1],
      ['Hier', 2],
      ['Vendredi 11 décembre', 1],
    ]);
  });
});
