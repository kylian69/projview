// Service worker des notifications (public/sw.js), exécuté dans un bac à
// sable avec un faux « self » : affichage, badge, ouverture au toucher.
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import vm from 'node:vm';
import { describe, expect, it } from 'vitest';

const code = readFileSync(fileURLToPath(new URL('../../public/sw.js', import.meta.url)), 'utf8');
const ORIGIN = 'https://projview.example';

function load() {
  /** @type {Record<string, Function>} */
  const listeners = {};
  /** @type {any[]} */
  const shown = [];
  /** @type {any[]} */
  const badge = [];
  /** @type {string[]} */
  const opened = [];
  /** @type {any[]} */
  const windows = [];
  const self = {
    location: { origin: ORIGIN },
    addEventListener: (/** @type {string} */ t, /** @type {Function} */ f) => (listeners[t] = f),
    skipWaiting: () => {},
    registration: {
      showNotification: async (/** @type {string} */ title, /** @type {any} */ opts) =>
        shown.push({ title, ...opts }),
    },
    navigator: {
      setAppBadge: async (/** @type {number} */ n) => badge.push(n),
      clearAppBadge: async () => badge.push(0),
    },
    clients: {
      claim: async () => {},
      matchAll: async () => windows,
      openWindow: async (/** @type {string} */ u) => opened.push(u),
    },
  };
  vm.runInNewContext(code, { self, URL });
  /** @param {string} type @param {any} ev */
  async function fire(type, ev) {
    /** @type {Promise<any>[]} */
    const waits = [];
    listeners[type]({ ...ev, waitUntil: (/** @type {Promise<any>} */ p) => waits.push(p) });
    await Promise.all(waits);
  }
  return { fire, shown, badge, opened, windows };
}

/** @param {any} msg */
const pushEvent = (msg) => ({
  data: {
    json: () => (typeof msg === 'string' ? JSON.parse(msg) : msg),
  },
});

describe('service worker', () => {
  it('affiche la charge déclarative avec son tag et met le badge', async () => {
    const w = load();
    await w.fire(
      'push',
      pushEvent({
        web_push: 8030,
        notification: {
          title: 'projview',
          body: 'Codex · attend ta permission',
          navigate: ORIGIN + '/#/session/codex-1',
          tag: 'session-codex-1',
          app_badge: '2',
          data: { kind: 'permission', session_id: 'codex-1' },
        },
      }),
    );
    expect(w.shown).toHaveLength(1);
    expect(w.shown[0]).toMatchObject({
      title: 'projview',
      body: 'Codex · attend ta permission',
      tag: 'session-codex-1',
      data: { navigate: ORIGIN + '/#/session/codex-1', kind: 'permission', session_id: 'codex-1' },
    });
    expect(w.badge).toEqual([2]);
  });

  it('affiche une notification neutre si la charge est illisible', async () => {
    const w = load();
    await w.fire('push', pushEvent('{pas du json'));
    expect(w.shown[0]).toMatchObject({ title: 'projview', body: 'Une action attend' });
    expect(w.shown[0].tag).toBeUndefined();
  });

  it('efface le badge à zéro', async () => {
    const w = load();
    await w.fire('push', pushEvent({ notification: { title: 't', app_badge: '0' } }));
    expect(w.badge).toEqual([0]);
  });

  it('ouvre la session au toucher, et seulement sur projview', async () => {
    const w = load();
    let closed = false;
    const click = (/** @type {string} */ nav) => ({
      notification: { close: () => (closed = true), data: { navigate: nav } },
    });
    await w.fire('notificationclick', click(ORIGIN + '/#/session/abc'));
    expect(closed).toBe(true);
    expect(w.opened).toEqual([ORIGIN + '/#/session/abc']);
    await w.fire('notificationclick', click('https://ailleurs.example/piege'));
    expect(w.opened[1]).toBe(ORIGIN + '/#/');
  });

  it('réutilise la fenêtre ouverte', async () => {
    const w = load();
    /** @type {string[]} */
    const nav = [];
    let focused = false;
    w.windows.push({
      url: ORIGIN + '/#/',
      focus: async () => (focused = true),
      navigate: async (/** @type {string} */ u) => nav.push(u),
    });
    await w.fire('notificationclick', {
      notification: { close: () => {}, data: { navigate: ORIGIN + '/#/session/x' } },
    });
    expect(focused).toBe(true);
    expect(nav).toEqual([ORIGIN + '/#/session/x']);
    expect(w.opened).toEqual([]);
  });
});
