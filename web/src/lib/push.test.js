import { describe, expect, it } from 'vitest';
import {
  deviceLabel,
  keyBytes,
  pushSupport,
  savedDevice,
  saveDevice,
  setBadge,
  staleNotifications,
  subscribeError,
} from './push.js';

const IPHONE =
  'Mozilla/5.0 (iPhone; CPU iPhone OS 27_3 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/27.3 Mobile/15E148 Safari/604.1';
const CHROME_LINUX =
  'Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36';

/** @param {any} over */
function win(over = {}) {
  const { standalone, ...nav } = over;
  return {
    navigator: { userAgent: CHROME_LINUX, serviceWorker: {}, ...nav },
    PushManager: function () {},
    Notification: function () {},
    matchMedia: () => ({ matches: !!standalone }),
  };
}

describe('pushSupport', () => {
  it('demande l’écran d’accueil sur iPhone dans Safari', () => {
    expect(pushSupport(win({ userAgent: IPHONE }))).toBe('install');
  });
  it('accepte l’application de l’écran d’accueil', () => {
    expect(pushSupport(win({ userAgent: IPHONE, standalone: true }))).toBe('ok');
  });
  it('accepte Chrome au bureau', () => {
    expect(pushSupport(win())).toBe('ok');
  });
  it('signale un navigateur sans Web Push', () => {
    expect(pushSupport({ navigator: { userAgent: CHROME_LINUX } })).toBe('unsupported');
  });
});

describe('deviceLabel', () => {
  it('nomme l’appareil', () => {
    expect(deviceLabel(IPHONE, true)).toBe('iPhone (application)');
    expect(deviceLabel(CHROME_LINUX)).toBe('Linux (Chrome)');
  });
});

describe('keyBytes', () => {
  it('décode le base64 URL sans remplissage', () => {
    expect([...keyBytes('_-8')]).toEqual([255, 239]);
  });
});

describe('appareil gardé', () => {
  it('lit et efface l’identifiant', () => {
    /** @type {Record<string, string>} */
    const m = {};
    const storage = {
      getItem: (/** @type {string} */ k) => m[k] ?? null,
      setItem: (/** @type {string} */ k, /** @type {string} */ v) => (m[k] = v),
      removeItem: (/** @type {string} */ k) => delete m[k],
    };
    expect(savedDevice(storage)).toBe(null);
    saveDevice(7, storage);
    expect(savedDevice(storage)).toBe(7);
    saveDevice(null, storage);
    expect(savedDevice(storage)).toBe(null);
  });
});

describe('setBadge', () => {
  it('met ou efface le badge', () => {
    /** @type {any[]} */
    const calls = [];
    const nav = {
      setAppBadge: (/** @type {number} */ n) => (calls.push(['set', n]), Promise.resolve()),
      clearAppBadge: () => (calls.push(['clear']), Promise.resolve()),
    };
    setBadge(3, nav);
    setBadge(0, nav);
    setBadge(2, {}); // sans API Badging : rien
    expect(calls).toEqual([['set', 3], ['clear']]);
  });
});

describe('staleNotifications', () => {
  it('retire les attentes closes seulement', () => {
    const list = [
      { data: { kind: 'permission', session_id: 'a' } },
      { data: { kind: 'permission', session_id: 'b' } },
      { data: { kind: 'turn', session_id: 'a' } },
      { data: {} },
    ];
    expect(staleNotifications(list, new Set(['b']))).toEqual([list[0]]);
  });
});

describe('subscribeError', () => {
  it('traduit les refus du navigateur', () => {
    expect(
      subscribeError({
        name: 'NotAllowedError',
        message: 'Registration failed - permission denied',
      }),
    ).toMatch(/autorise les notifications/);
    expect(subscribeError(new Error('boum'))).toBe('Abonnement impossible : boum');
  });
});
