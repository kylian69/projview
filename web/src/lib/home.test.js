import { describe, expect, it } from 'vitest';
import {
  activeCount,
  defaultFilters,
  filterChoices,
  HOME_KEY,
  homeList,
  isDefault,
  loadFilters,
  saveFilters,
} from './home.js';

const now = Date.parse('2026-12-22T12:00:00Z');
const s = (/** @type {string} */ id, /** @type {any} */ o) => ({
  id,
  agent: id.startsWith('codex-') ? 'codex' : 'claude',
  state: 'idle',
  machine: 'vm',
  cwd: '/p',
  title: id,
  started_at: '2026-12-22T09:00:00.000Z',
  last_event_at: '2026-12-22T11:50:00.000Z',
  ...o,
});
const list = [
  s('a', {
    title: 'Écrire la migration',
    project_id: 1,
    project_name: 'Alpha',
    last_event_at: '2026-12-22T11:59:00.000Z',
  }),
  s('codex-b', { title: 'corriger le bug', project_id: 2, project_name: 'Bêta', state: 'waiting' }),
  s('c', { title: 'Bilan', machine: 'mac', started_at: '2026-12-22T11:00:00.000Z' }),
  s('d', { title: 'ancienne', state: 'closed', last_event_at: '2026-12-22T08:00:00.000Z' }),
];
/** @type {any} */
const notes = {
  c: { session_id: 'c', key: '1', created_at: '2026-12-22T11:00:00.000Z' },
  a: { session_id: 'a', key: '1', created_at: '2026-12-22T10:00:00.000Z', read_at: 'x' },
};
const ids = (/** @type {any} */ o) =>
  homeList(list, { ...defaultFilters(), ...o }, notes, now).map((x) => x.id);

describe('homeList', () => {
  it('cinq tris', () => {
    expect(ids({})).toEqual(['codex-b', 'a', 'c', 'd']);
    expect(ids({ sort: 'activity' })).toEqual(['a', 'codex-b', 'c', 'd']);
    expect(ids({ sort: 'notification' })).toEqual(['c', 'a', 'codex-b', 'd']);
    expect(ids({ sort: 'created' })[0]).toBe('c');
    expect(ids({ sort: 'title' })).toEqual(['d', 'c', 'codex-b', 'a']);
  });
  it('filtres seuls et combinés', () => {
    expect(ids({ q: 'ECRIRE migr' })).toEqual(['a']);
    expect(ids({ project: '2' })).toEqual(['codex-b']);
    expect(ids({ project: 'none' })).toEqual(['c', 'd']);
    expect(ids({ agent: 'codex' })).toEqual(['codex-b']);
    expect(ids({ machine: 'mac' })).toEqual(['c']);
    expect(ids({ state: 'closed' })).toEqual(['d']);
    expect(ids({ unread: true })).toEqual(['c']);
    expect(ids({ unread: true, agent: 'codex' })).toEqual([]);
  });
  it('ne modifie pas la liste reçue', () => {
    const before = list.map((x) => x.id);
    ids({ sort: 'title' });
    expect(list.map((x) => x.id)).toEqual(before);
  });
});

describe('filtres gardés', () => {
  const store = (/** @type {string | null} */ v) => ({ getItem: () => v });
  it('aller et retour', () => {
    let saved = '';
    const f = { ...defaultFilters(), q: 'x', agent: 'codex', sort: 'title', unread: true };
    saveFilters(f, { setItem: (k, v) => (saved = k === HOME_KEY ? v : '') });
    expect(loadFilters(store(saved))).toEqual(f);
    expect(activeCount(f)).toBe(3);
    expect(isDefault(f)).toBe(false);
    expect(isDefault({ ...defaultFilters(), sort: 'title' })).toBe(false);
  });
  it('contenu inconnu ou illisible : valeurs par défaut', () => {
    for (const v of [null, '{', 'null', '[]', '{"sort":"x","agent":"y","state":"z","q":3}']) {
      expect(isDefault(loadFilters(store(v)))).toBe(true);
    }
    const blocked = {
      getItem: () => {
        throw new Error('interdit');
      },
    };
    expect(isDefault(loadFilters(blocked))).toBe(true);
  });
});

it('filterChoices garde une valeur choisie mais disparue', () => {
  const c = filterChoices(list, { ...defaultFilters(), project: '9', machine: 'pc' });
  expect(c.projects.map((p) => p.key)).toEqual(['1', '2', 'none', '9']);
  expect(c.machines).toEqual(['mac', 'pc', 'vm']);
});
