import { describe, expect, it } from 'vitest';
import {
  tokenTotal,
  formatCost,
  formatPct,
  formatTokens,
  gaugeLevel,
  gaugeWidth,
  prepareSeries,
  axisCost,
  resetLabel,
  statusOf,
} from './usage.js';

// Espace insécable fine éventuelle de Intl : comparer sans espaces spéciaux.
const n = (/** @type {string} */ s) => s.replace(/\s/g, ' ');

describe('formats', () => {
  it('tokens', () => {
    expect(formatTokens(950)).toBe('950');
    expect(n(formatTokens(34520))).toBe('34,5 k');
    expect(n(formatTokens(1_000_000))).toBe('1 M');
    expect(formatTokens(null)).toBe('—');
  });
  it('coût', () => {
    expect(n(formatCost(0.0096))).toBe('0,01 $');
    expect(n(formatCost(12.3))).toBe('12,30 $');
    expect(formatCost(0.001)).toBe('< 0,01 $');
    expect(n(formatCost(0))).toBe('0,00 $');
    expect(formatCost(undefined)).toBe('—');
  });
  it('pourcentage', () => {
    expect(formatPct(8.63)).toBe('9 %');
    expect(formatPct(null)).toBe('—');
  });
});

describe('jauge', () => {
  it('niveaux et libellés', () => {
    expect(gaugeLevel(50).level).toBe('ok');
    expect(gaugeLevel(70).level).toBe('warn');
    expect(gaugeLevel(85)).toEqual({ level: 'high', label: 'presque plein' });
    expect(gaugeLevel(undefined).level).toBe('none');
  });
  it('largeur bornée', () => {
    expect(gaugeWidth(120)).toBe(100);
    expect(gaugeWidth(-3)).toBe(0);
    expect(gaugeWidth(null)).toBe(0);
  });
});

describe('courbes', () => {
  it('sépare le contexte principal et garde tout le coût', () => {
    const s = prepareSeries({
      points: [
        { ts: '2026-12-11T10:00:00Z', context: 1000, cum_cost: 0.1 },
        { ts: '2026-12-11T10:01:00Z', context: 50000, cum_cost: 0.2, sidechain: true },
        { ts: '2026-12-11T10:02:00Z', context: 2000, cum_cost: 0.3 },
        { ts: 'invalide', context: 1, cum_cost: 1 },
      ],
      compactions: [
        { ts: '2026-12-11T10:03:00Z', trigger: 'auto', pre_tokens: 2000, post_tokens: 300 },
      ],
    });
    expect(s.context.map((p) => p[1])).toEqual([1000, 2000, 2000]);
    expect(s.cost.map((p) => p[1])).toEqual([0.1, 0.2, 0.3]);
    expect(s.subagentMessages).toBe(1);
    expect(s.compactions[0]).toMatchObject({ label: 'compaction auto', pre: 2000, post: 300 });
  });
  it('coupe la courbe aux compactions et aux longues pauses', () => {
    const s = prepareSeries({
      points: [
        { ts: '2026-12-11T10:00:00Z', context: 300000, cum_cost: 1 },
        { ts: '2026-12-11T10:10:00Z', context: 70000, cum_cost: 2 },
        { ts: '2026-12-11T13:00:00Z', context: 90000, cum_cost: 3 },
      ],
      compactions: [
        { ts: '2026-12-11T10:05:00Z', trigger: 'manual', pre_tokens: 310000, post_tokens: 18000 },
      ],
    });
    expect(s.context.map((p) => p[1])).toEqual([300000, 310000, null, 70000, null, 90000]);
    expect(s.context[1][0]).toBe(Date.parse('2026-12-11T10:05:00Z'));
    // Une compaction après une longue pause ne relie pas l'avant et l'après.
    const t = prepareSeries({
      points: [{ ts: '2026-12-11T10:00:00Z', context: 1000, cum_cost: 1 }],
      compactions: [{ ts: '2026-12-11T15:00:00Z', trigger: 'manual', pre_tokens: 1200 }],
    });
    expect(t.context.map((p) => p[1])).toEqual([1000, null, 1200]);
  });
  it('série vide', () => {
    expect(prepareSeries(/** @type {any} */ (null))).toEqual({
      context: [],
      cost: [],
      compactions: [],
      subagentMessages: 0,
    });
  });
});

describe('axe du coût', () => {
  it('décimales selon l’échelle', () => {
    expect(n(axisCost(0.015, 0.02))).toBe('0,015 $');
    expect(n(axisCost(0.02, 0.02))).toBe('0,020 $');
    expect(n(axisCost(20, 22.4))).toBe('20,00 $');
  });
});

describe('divers', () => {
  it('quota', () => {
    const now = Date.parse('2026-12-11T12:00:00Z');
    expect(resetLabel(now / 1000 + 3600, now)).toMatch(/^\d\d:\d\d$/);
    expect(resetLabel(now / 1000 + 5 * 86400, now)).toMatch(/\. \d\d:\d\d$|^\S+ \d\d:\d\d$/);
    expect(resetLabel(undefined, now)).toBe('');
  });
  it('instantané', () => {
    expect(statusOf({ status: { cost_usd: 1 } })).toEqual({ cost_usd: 1 });
    expect(statusOf({})).toBeNull();
  });
});

it('additionne une seule fois les entrées en cache et les sorties Codex', () => {
  expect(tokenTotal({ tokens_in: 80, cache_read: 40, tokens_out: 20 })).toBe(140);
});
