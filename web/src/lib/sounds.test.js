import { describe, expect, it } from 'vitest';
import { RATE, synth, VOICES, wav } from './sounds.js';

describe('sons', () => {
  it('synthétise chaque son, borné et proportionné au volume', () => {
    for (const name of Object.keys(VOICES)) {
      const loud = synth(name, 100);
      const soft = synth(name, 30);
      const peak = (/** @type {Float32Array} */ a) =>
        a.reduce((m, x) => Math.max(m, Math.abs(x)), 0);
      expect(loud.length).toBeGreaterThan(RATE * 0.2);
      expect(peak(loud)).toBeGreaterThan(0.05);
      expect(peak(loud)).toBeLessThanOrEqual(1);
      expect(peak(soft)).toBeLessThan(peak(loud));
      expect(peak(synth(name, 0))).toBe(0);
    }
  });

  it('produit un WAV PCM mono valide', () => {
    const s = synth('bip', 50);
    const w = wav(s);
    const v = new DataView(w.buffer);
    const txt = (/** @type {number} */ o) => String.fromCharCode(...w.slice(o, o + 4));
    expect(txt(0)).toBe('RIFF');
    expect(txt(8)).toBe('WAVE');
    expect(v.getUint16(22, true)).toBe(1);
    expect(v.getUint32(24, true)).toBe(RATE);
    expect(v.getUint32(40, true)).toBe(s.length * 2);
    expect(w.length).toBe(44 + s.length * 2);
  });

  it('un son inconnu donne un silence court (déblocage)', () => {
    const s = synth('silence', 0);
    expect(s.length).toBeGreaterThan(0);
    expect(s.every((x) => x === 0)).toBe(true);
  });
});
