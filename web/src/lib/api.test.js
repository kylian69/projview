import { describe, expect, it } from 'vitest';
import { answerPermission, api, ApiError, AuthError, login, setPin } from './api.js';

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
  it("épingle avec l'en-tête exigé par le serveur", async () => {
    /** @type {any[]} */
    const calls = [];
    const f = async (/** @type {any} */ url, /** @type {any} */ init) => {
      calls.push([url, init]);
      return new Response(JSON.stringify({ session: { id: 'a b', pinned_at: 'x' } }), {
        status: 200,
      });
    };
    expect((await setPin('a b', true, f)).pinned_at).toBe('x');
    await setPin('a b', false, f);
    expect(calls[0][0]).toBe('/api/sessions/a%20b/pin');
    expect(calls.map((c) => c[1].method)).toEqual(['PUT', 'DELETE']);
    expect(calls[0][1].headers['X-Projview']).toBe('1');
  });
  it("garde le code d'erreur du serveur", async () => {
    const err = await api(
      '/api/x',
      {},
      fake(403, { error: 'PIN incorrect', code: 'pin_invalid', remaining: 2 }),
    ).catch((e) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect(err.status).toBe(403);
    expect(err.body.remaining).toBe(2);
  });
  it("n'envoie le PIN que pour autoriser", async () => {
    /** @type {any[]} */
    const bodies = [];
    const f = async (/** @type {any} */ _url, /** @type {any} */ init) => {
      bodies.push(JSON.parse(init.body));
      return new Response(JSON.stringify({ permission: { id: 'p' } }), { status: 200 });
    };
    await answerPermission('p', 'allow', '482913', f);
    await answerPermission('p', 'deny', '482913', f);
    expect(bodies).toEqual([{ decision: 'allow', pin: '482913' }, { decision: 'deny' }]);
  });
});
