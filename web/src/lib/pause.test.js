import { describe, expect, it } from 'vitest';
import { effectiveState } from './format.js';
import { pauseInfo, untilLabel } from './pause.js';

const now = Date.parse('2026-12-11T23:30:00Z');
const base = {
  state: 'limited',
  last_event_at: '2026-12-11T22:16:41Z',
  limited_until: '2026-12-12T01:40:00Z',
};

describe('pause après une limite', () => {
  it('formate le délai', () => {
    expect(untilLabel(12 * 60000)).toBe('dans\u00a012\u00a0min');
    expect(untilLabel(130 * 60000)).toBe('dans\u00a02\u00a0h\u00a010');
    expect(untilLabel(120 * 60000)).toBe('dans\u00a02\u00a0h');
    expect(untilLabel(1000)).toBe('dans\u00a01\u00a0min');
  });

  it('reste en pause au-delà de 30 min sans événement, jusqu’à 1 h après la levée', () => {
    expect(effectiveState(base, now)).toBe('limited');
    expect(effectiveState(base, Date.parse('2026-12-12T02:39:00Z'))).toBe('limited');
    expect(effectiveState(base, Date.parse('2026-12-12T02:41:00Z'))).toBe('silent');
    expect(effectiveState({ ...base, limited_until: undefined }, now)).toBe('silent');
  });

  it('décrit la reprise prévue, annulée ou absente', () => {
    const planned = { ...base, resume_at: '2026-12-12T01:41:00Z' };
    const p = pauseInfo(planned, now);
    expect(p?.text).toMatch(/^Reprise automatique à \d\d:41 \(dans\u00a02\u00a0h\u00a011\)$/);
    expect(p?.canToggle).toBe(true);
    expect(pauseInfo(planned, Date.parse('2026-12-12T01:42:00Z'))?.text).toBe(
      'Reprise automatique imminente',
    );
    const c = pauseInfo({ ...planned, autoresume_cancelled: true }, now);
    expect(c?.text).toMatch(/^Reprise automatique annulée · limite levée à \d\d:40$/);
    expect(c?.cancelled).toBe(true);
    const none = pauseInfo(base, now);
    expect(none?.text).toMatch(/pas de reprise automatique prévue$/);
    expect(none?.canToggle).toBe(false);
    expect(pauseInfo({ ...base, state: 'working' }, now)).toBeNull();
  });
});

describe('sessions en pause à traiter', async () => {
  const { todoCount } = await import('./sessions.js');
  it('ne compte une pause que sans reprise prévue', () => {
    const planned = { ...base, id: 'a', resume_at: '2026-12-12T01:41:00Z' };
    expect(todoCount([planned], now)).toBe(0);
    expect(todoCount([{ ...planned, autoresume_cancelled: true }], now)).toBe(1);
    expect(todoCount([{ ...base, id: 'b' }], now)).toBe(1);
  });
});
