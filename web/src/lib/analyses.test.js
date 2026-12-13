import { describe, expect, it } from 'vitest';
import { compare, countByStatus, few, shortDate, statusInfo } from './analyses.js';

/** @returns {any} */
const an = (
  /** @type {string} */ at,
  /** @type {number} */ pct,
  /** @type {any[]} */ ms,
  phase = 'Phase 2',
) => ({
  id: 1,
  created_at: at,
  trigger: 'manual',
  cost_usd: 0.2,
  duration_ms: 1000,
  result: { phase, summary: 's', progress_pct: pct, milestones: ms, risks: [], next_steps: [] },
});

describe('analyses', () => {
  it('compare deux analyses', () => {
    const prev = an('2026-12-10T09:00:00Z', 40, [
      { title: 'Socle', status: 'done' },
      { title: 'Sessions en direct', status: 'in_progress' },
      { title: 'Projets', status: 'todo' },
      { title: 'Ancien jalon', status: 'todo' },
    ]);
    const cur = an(
      '2026-12-12T09:00:00Z',
      52.4,
      [
        { title: 'Socle', status: 'done' },
        { title: 'sessions  en direct', status: 'done' },
        { title: 'Projets', status: 'in_progress' },
        { title: 'Analyse', status: 'todo' },
      ],
      'Phase 3',
    );
    const c = compare(cur, prev);
    expect(c).toMatchObject({
      since: '10/12',
      delta: 12,
      deltaLabel: '+12 points',
      phaseChanged: true,
      prevPhase: 'Phase 2',
      finished: ['sessions  en direct'],
      started: ['Projets'],
      added: ['Analyse'],
      removed: ['Ancien jalon'],
    });
    expect(compare(prev, cur)?.deltaLabel).toBe('−12 points');
    expect(compare(cur, cur)?.deltaLabel).toBe('±0 point');
    expect(compare(cur, undefined)).toBeNull();
  });

  it('libellés', () => {
    expect(statusInfo('done').label).toBe('Fait');
    expect(statusInfo('inconnu').label).toBe('À faire');
    expect(shortDate('pas une date')).toBe('');
    expect(few(['a', 'b', 'c', 'd'])).toBe('a · b · c · d');
    expect(few(['a', 'b', 'c', 'd', 'e'])).toBe('a · b · c et 2 autres');
    expect(
      countByStatus([
        { title: 'a', status: 'done' },
        { title: 'b', status: 'todo' },
      ]),
    ).toEqual({
      done: 1,
      in_progress: 0,
      todo: 1,
    });
  });
});
