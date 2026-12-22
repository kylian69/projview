import { describe, expect, it } from 'vitest';
import {
  applyPermission,
  isCodex,
  pendingFor,
  pinComplete,
  pinErrorText,
  remainingLabel,
  requestPatch,
  requestText,
} from './permissions.js';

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

describe('requestPatch', () => {
  it('recolle les morceaux et qualifie les lignes', () => {
    const tool_input = JSON.stringify({
      files: ['a.js'],
      patch: ['*** Update File: a.js\n@@\n-x\n', '+y\n z'],
    });
    const r = requestPatch(p({ tool_input }));
    expect(r?.files).toEqual(['a.js']);
    expect(r?.lines.map((l) => l.kind)).toEqual(['head', 'head', 'del', 'add', '']);
    expect(r?.lines.map((l) => l.text).join('\n')).toBe('*** Update File: a.js\n@@\n-x\n+y\n z');
  });
  it('rien pour une commande ou une entrée illisible', () => {
    expect(requestPatch(p({ tool_input: '{"command":"ls"}' }))).toBeNull();
    expect(requestPatch(p({ tool_input: '{"patch":["tron' }))).toBeNull();
  });
});

describe('PIN', () => {
  it('reconnaît un PIN complet', () => {
    expect(pinComplete('482913')).toBe(true);
    expect(pinComplete('48291')).toBe(false);
    expect(pinComplete('48291a')).toBe(false);
    expect(pinComplete('4829130')).toBe(false);
  });
  it('explique les erreurs du serveur', () => {
    expect(pinErrorText({ code: 'pin_invalid', remaining: 3 })).toBe(
      'PIN incorrect : encore 3\u00a0essais avant le blocage.',
    );
    expect(pinErrorText({ code: 'pin_invalid', remaining: 1 })).toContain('1\u00a0essai avant');
    expect(pinErrorText({ code: 'pin_locked', locked_until: '2026-12-16T12:15:00Z' })).toContain(
      'bloquées jusqu',
    );
    expect(pinErrorText({ code: 'pin_unconfigured' })).toContain('Aucun PIN');
    expect(pinErrorText({ error: 'autre' })).toBe('');
  });
});

it('distingue deux sessions de même identifiant source', () => {
  const map = applyPermission(applyPermission({}, p({})), p({ id: 'b', session_id: 'codex-s' }));
  expect(isCodex(map.s.session_id)).toBe(false);
  expect(isCodex(map['codex-s'].session_id)).toBe(true);
  expect(map['codex-s'].id).toBe('b');
});
