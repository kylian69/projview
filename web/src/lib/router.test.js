import { describe, expect, it } from 'vitest';
import { parseHash, sessionHref } from './router.js';

describe('router', () => {
  it('reconnaît les pages', () => {
    expect(parseHash('')).toEqual({ page: 'home' });
    expect(parseHash('#/')).toEqual({ page: 'home' });
    expect(parseHash('#/session/abc-123')).toEqual({ page: 'session', id: 'abc-123' });
    expect(parseHash('#/session/abc/')).toEqual({ page: 'session', id: 'abc' });
    expect(parseHash('#/session/')).toEqual({ page: 'home' });
    expect(parseHash('#/session/%E0%A4%A')).toEqual({ page: 'home' });
    expect(parseHash('#/autre')).toEqual({ page: 'home' });
  });
  it('fait l’aller-retour des identifiants', () => {
    const id = 'a b/c';
    expect(parseHash(sessionHref(id))).toEqual({ page: 'session', id });
  });
});
