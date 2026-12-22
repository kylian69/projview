import { describe, expect, it } from 'vitest';
import {
  applyNotification,
  applyReadUntil,
  ATTENTION_MS,
  isUnread,
  noteLabel,
  seen,
  unreadList,
} from './notifications.js';

const n = (
  /** @type {string} */ id,
  /** @type {string} */ key,
  at = 0,
  /** @type {any} */ o = {},
) => ({
  session_id: id,
  kind: 'wait',
  key,
  created_at: `2026-12-22T10:00:0${at}.000Z`,
  ...o,
});
const R = '2026-12-22T10:05:00.000Z';

describe('applyNotification', () => {
  it('une seule par conversation, la plus récente en tête', () => {
    let m = applyNotification({}, n('a', '1', 1));
    m = applyNotification(m, n('b', '1', 2));
    m = applyNotification(m, n('a', '2', 3));
    expect(unreadList(m).map((x) => `${x.session_id}${x.key}`)).toEqual(['a2', 'b1']);
  });
  it('ignore les réponses en retard', () => {
    let m = applyNotification({}, n('a', '2', 3));
    m = applyNotification(m, n('a', '1', 1, { read_at: R }));
    expect(m.a.key).toBe('2');
    m = applyNotification(m, n('a', '2', 3, { read_at: R }));
    m = applyNotification(m, n('a', '2', 3));
    expect(isUnread(m.a)).toBe(false);
  });
});

it('tout lire laisse non lue une alerte arrivée entre-temps', () => {
  const m = { a: n('a', '1', 1), b: n('b', '1', 2), c: n('c', '1', 3) };
  expect(unreadList(applyReadUntil(m, m.b.created_at, R)).map((x) => x.session_id)).toEqual(['c']);
});

it('une page laissée ouverte ne marque pas comme lue', () => {
  expect(seen(n('a', '1'), 1000, 1000 + ATTENTION_MS)).toBe(true);
  expect(seen(n('a', '1'), 1000, 1001 + ATTENTION_MS)).toBe(false);
  expect(seen(n('a', '1', 0, { read_at: R }), 1000, 1000)).toBe(false);
  expect(seen(undefined, 1000, 1000)).toBe(false);
});

it('libellés', () => {
  expect(noteLabel('limit')).toMatch('Limite');
  expect(noteLabel('nouveau')).toBe('Notification');
});
