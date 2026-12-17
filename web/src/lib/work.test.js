import { describe, expect, it } from 'vitest';
import { costPerCommit, shortHash } from './work.js';

describe('work', () => {
  it('abrège le hash', () => {
    expect(shortHash('0123456789abcdef')).toBe('0123456');
  });
  it('répartit le coût sur les commits', () => {
    expect(costPerCommit({ cost_usd: 3 }, 4)).toBe(0.75);
    expect(costPerCommit({ cost_usd: 0 }, 2)).toBe(null); // Codex : pas de coût
    expect(costPerCommit({ cost_usd: 3 }, 0)).toBe(null);
    expect(costPerCommit(null, 2)).toBe(null);
  });
});
