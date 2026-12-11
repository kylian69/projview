import { describe, expect, it } from 'vitest';
import { checkHealth } from './health.js';

/** @param {number} status @param {object} body */
const fakeFetch = (status, body) => async () =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

describe('checkHealth', () => {
  it('signale un serveur sain', async () => {
    const r = await checkHealth(fakeFetch(200, { status: 'ok', db: 'ok', version: '1.0' }));
    expect(r).toEqual({ ok: true, label: 'Serveur joignable', version: '1.0' });
  });

  it('signale une base en erreur', async () => {
    const r = await checkHealth(fakeFetch(503, { status: 'error', db: 'injoignable' }));
    expect(r.ok).toBe(false);
    expect(r.label).toContain('injoignable');
  });

  it('signale un serveur injoignable', async () => {
    const r = await checkHealth(async () => {
      throw new Error('réseau');
    });
    expect(r).toEqual({ ok: false, label: 'Serveur injoignable' });
  });
});
