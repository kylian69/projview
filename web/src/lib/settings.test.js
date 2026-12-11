import { describe, expect, it } from 'vitest';
import {
  allowReplay,
  defaults,
  inQuiet,
  loadSettings,
  normalize,
  saveSettings,
  soundFor,
  STORAGE_KEY,
} from './settings.js';

const at = (hhmm) => new Date(2026, 11, 11, Number(hhmm.slice(0, 2)), Number(hhmm.slice(3)));

describe('réglages des sons', () => {
  it('remplace les valeurs invalides par défaut', () => {
    expect(normalize(null)).toEqual(defaults());
    expect(normalize('x')).toEqual(defaults());
    const n = normalize({
      kinds: { turn: { enabled: false, sound: 'sirène' }, wait: { sound: 'bip' }, context: 3 },
      volume: 250,
      quiet: { enabled: true, start: '25:00', end: '06:15' },
      scope: 'tout',
    });
    expect(n.kinds.turn).toEqual({ enabled: false, sound: 'goutte' });
    expect(n.kinds.wait).toEqual({ enabled: true, sound: 'bip' });
    expect(n.kinds.context).toEqual(defaults().kinds.context);
    expect(n.volume).toBe(100);
    expect(n.quiet).toEqual({ enabled: true, start: '22:00', end: '06:15' });
    expect(n.scope).toBe('all');
  });

  it('lit et écrit le stockage, même corrompu', () => {
    /** @type {Record<string, string>} */
    const mem = {};
    const storage = {
      getItem: (/** @type {string} */ k) => mem[k] ?? null,
      setItem: (/** @type {string} */ k, /** @type {string} */ v) => (mem[k] = v),
    };
    expect(loadSettings(storage)).toEqual(defaults());
    mem[STORAGE_KEY] = '{pas du json';
    expect(loadSettings(storage)).toEqual(defaults());
    const s = defaults();
    s.volume = 20;
    s.scope = 'pinned';
    saveSettings(s, storage);
    expect(loadSettings(storage)).toEqual(s);
    expect(loadSettings(undefined)).toEqual(defaults());
  });

  it('reconnaît les heures de silence, y compris après minuit', () => {
    const night = { enabled: true, start: '22:00', end: '07:30' };
    expect(inQuiet(at('23:10'), night)).toBe(true);
    expect(inQuiet(at('22:00'), night)).toBe(true);
    expect(inQuiet(at('03:00'), night)).toBe(true);
    expect(inQuiet(at('07:30'), night)).toBe(false);
    expect(inQuiet(at('12:00'), night)).toBe(false);
    expect(inQuiet(at('23:10'), { ...night, enabled: false })).toBe(false);
    const day = { enabled: true, start: '12:00', end: '14:00' };
    expect(inQuiet(at('13:00'), day)).toBe(true);
    expect(inQuiet(at('14:00'), day)).toBe(false);
    expect(inQuiet(at('13:00'), { ...day, end: '12:00' })).toBe(false);
  });

  it('choisit le son selon la transition', () => {
    const cfg = defaults();
    const s = (state, extra = {}) => ({ id: 'a', state, ...extra });
    expect(soundFor(s('working'), s('idle'), cfg, 80)).toBe('turn');
    expect(soundFor(s('working'), s('waiting'), cfg, 80)).toBe('wait');
    expect(soundFor(s('waiting'), s('waiting'), cfg, 80)).toBeNull();
    expect(soundFor(s('idle'), s('idle'), cfg, 80)).toBeNull();
    expect(soundFor(s('idle'), s('working'), cfg, 80)).toBeNull();
    expect(soundFor(undefined, s('idle'), cfg, 80)).toBeNull(); // session inconnue
    // Seuil de contexte : seulement au franchissement.
    expect(
      soundFor(s('working', { context_pct: 79 }), s('working', { context_pct: 81 }), cfg, 80),
    ).toBe('context');
    expect(
      soundFor(s('working', { context_pct: 82 }), s('working', { context_pct: 85 }), cfg, 80),
    ).toBeNull();
    expect(
      soundFor(s('working', { context_pct: 79 }), s('working', { context_pct: 90 }), cfg, 0),
    ).toBeNull();
    // Priorité à l'attente ; un son coupé laisse passer le suivant.
    const both = [s('working', { context_pct: 70 }), s('waiting', { context_pct: 85 })];
    expect(soundFor(both[0], both[1], cfg, 80)).toBe('wait');
    cfg.kinds.wait.enabled = false;
    expect(soundFor(both[0], both[1], cfg, 80)).toBe('context');
    cfg.kinds.turn.enabled = false;
    expect(soundFor(s('working'), s('idle'), cfg, 80)).toBeNull();
  });

  it('respecte la portée « épinglées seulement »', () => {
    const cfg = { ...defaults(), scope: /** @type {const} */ ('pinned') };
    expect(soundFor({ state: 'working' }, { state: 'idle' }, cfg, 0)).toBeNull();
    expect(soundFor({ state: 'working' }, { state: 'idle', pinned_at: 'x' }, cfg, 0)).toBe('turn');
  });

  it('ne rejoue pas un même son dans les 3 s', () => {
    /** @type {Record<string, number>} */
    const last = {};
    expect(allowReplay(last, 'turn', 1000)).toBe(true);
    expect(allowReplay(last, 'turn', 2500)).toBe(false);
    expect(allowReplay(last, 'wait', 2500)).toBe(true);
    expect(allowReplay(last, 'turn', 4000)).toBe(true);
  });
});
