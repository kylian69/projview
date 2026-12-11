import { describe, expect, it } from 'vitest';
import { api, AuthError, login } from './api.js';

const fake = (status, body) => async () =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

describe('api', () => {
  it('renvoie le corps JSON', async () => {
    expect(await api('/api/x', {}, fake(200, { a: 1 }))).toEqual({ a: 1 });
  });
  it('signale une connexion requise', async () => {
    await expect(api('/api/x', {}, fake(401, {}))).rejects.toBeInstanceOf(AuthError);
  });
  it("remonte le message d'erreur du serveur", async () => {
    await expect(api('/api/x', {}, fake(404, { error: 'session inconnue' }))).rejects.toThrow(
      'session inconnue',
    );
  });
  it('se connecte', async () => {
    expect(await login('t', fake(200, { ok: true }))).toBe(true);
    expect(await login('t', fake(401, {}))).toBe(false);
  });
});
