import { describe, expect, it } from 'vitest';
import { applyPermission, pendingFor, remainingLabel, requestText } from './permissions.js';

const p = (/** @type {any} */ o) => ({
  id: 'a',
  session_id: 's',
  status: 'pending',
  created_at: '2026-12-14T10:00:00.000Z',
  expires_at: '2026-12-14T10:10:00.000Z',
  ...o,
});

describe('applyPermission', () => {
  it('ajoute, remplace par plus récent, retire à la clôture', () => {
    let m = applyPermission({}, p({}));
    expect(m.s.id).toBe('a');
    m = applyPermission(m, p({ id: 'b', created_at: '2026-12-14T10:01:00.000Z' }));
    expect(m.s.id).toBe('b');
    // Clôture d'une ancienne demande : sans effet sur la nouvelle.
    expect(applyPermission(m, p({ status: 'expired' })).s.id).toBe('b');
    // Une ancienne demande reçue en retard ne remplace pas la nouvelle.
    expect(applyPermission(m, p({})).s.id).toBe('b');
    expect(applyPermission(m, p({ id: 'b', status: 'allowed' })).s).toBeUndefined();
    expect(applyPermission(m, null)).toBe(m);
  });
});

describe('pendingFor et remainingLabel', () => {
  const m = { s: p({}) };
  const now = Date.parse('2026-12-14T10:08:30Z');
  it('demande ouverte et temps restant', () => {
    expect(pendingFor(m, 's', now)?.id).toBe('a');
    expect(remainingLabel(m.s, now)).toBe('1\u00a0min\u00a030');
    expect(remainingLabel(m.s, Date.parse('2026-12-14T10:09:15Z'))).toBe('45\u00a0s');
    expect(remainingLabel(m.s, Date.parse('2026-12-14T10:08:00Z'))).toBe('2\u00a0min');
  });
  it('expirée côté navigateur', () => {
    expect(pendingFor(m, 's', Date.parse('2026-12-14T10:10:00Z'))).toBeNull();
    expect(pendingFor(m, 'autre', now)).toBeNull();
  });
});

describe('requestText', () => {
  it('commande, fichier, sinon résumé', () => {
    expect(requestText(p({ tool_input: '{"command":"npm test"}' }))).toBe('npm test');
    expect(requestText(p({ tool_input: '{"file_path":"/a/b"}' }))).toBe('/a/b');
    expect(requestText(p({ tool_input: '{"command":"tron…', summary: 'tronqué' }))).toBe('tronqué');
  });
});
