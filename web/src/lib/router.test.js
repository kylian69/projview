import { describe, expect, it } from 'vitest';
import { parseHash, projectHref, sessionHref } from './router.js';

describe('router', () => {
  it('reconnaît les pages', () => {
    expect(parseHash('')).toEqual({ page: 'home' });
    expect(parseHash('#/')).toEqual({ page: 'home' });
    expect(parseHash('#/session/abc-123')).toEqual({ page: 'session', id: 'abc-123' });
    expect(parseHash('#/session/abc/')).toEqual({ page: 'session', id: 'abc' });
    expect(parseHash('#/session/')).toEqual({ page: 'home' });
    expect(parseHash('#/session/%E0%A4%A')).toEqual({ page: 'home' });
    expect(parseHash('#/autre')).toEqual({ page: 'home' });
    expect(parseHash('#/reglages')).toEqual({ page: 'settings' });
    expect(parseHash('#/reglages/')).toEqual({ page: 'settings' });
    expect(parseHash('#/reglages/x')).toEqual({ page: 'home' });
  });
  it('reconnaît les projets', () => {
    expect(parseHash('#/projet/12')).toEqual({ page: 'project', id: 12 });
    expect(parseHash('#/projet/12/')).toEqual({ page: 'project', id: 12 });
    expect(parseHash('#/projet/0')).toEqual({ page: 'home' });
    expect(parseHash('#/projet/abc')).toEqual({ page: 'home' });
    expect(parseHash('#/projet/-1')).toEqual({ page: 'home' });
  });
  it('fait l’aller-retour des identifiants', () => {
    const id = 'a b/c';
    expect(parseHash(sessionHref(id))).toEqual({ page: 'session', id });
    expect(parseHash(projectHref(7))).toEqual({ page: 'project', id: 7 });
  });
});
