import { describe, expect, it } from 'vitest';
import {
  clock,
  effectiveState,
  eventLabel,
  folderName,
  modelName,
  placeName,
  reasonLabel,
  shortId,
  stateInfo,
  timeAgo,
} from './format.js';

const now = Date.parse('2026-12-11T12:00:00Z');

describe('stateInfo', () => {
  it('donne un libellé et une couleur pour chaque état', () => {
    expect(stateInfo('waiting')).toMatchObject({ label: 'Attend ton action', tone: 'waiting' });
    expect(stateInfo('working').label).toBe('Travaille');
    expect(stateInfo('idle').label).toBe('Tour terminé');
    expect(stateInfo('error').tone).toBe('error');
    expect(stateInfo('closed').label).toBe('Fermée');
    expect(stateInfo('nimporte').label).toBe('État inconnu');
  });
  it('classe les états qui demandent une action en tête', () => {
    expect(stateInfo('waiting').rank).toBeLessThan(stateInfo('working').rank);
    expect(stateInfo('error').rank).toBeLessThan(stateInfo('idle').rank);
  });
});

describe('effectiveState', () => {
  it('passe en silencieuse après 30 min sans événement', () => {
    expect(effectiveState({ state: 'working', last_event_at: '2026-12-11T11:29:00Z' }, now)).toBe(
      'silent',
    );
    expect(effectiveState({ state: 'working', last_event_at: '2026-12-11T11:31:00Z' }, now)).toBe(
      'working',
    );
  });
  it('ne touche pas une session fermée', () => {
    expect(effectiveState({ state: 'closed', last_event_at: '2026-12-01T00:00:00Z' }, now)).toBe(
      'closed',
    );
  });
});

describe('formats', () => {
  it('formate les durées écoulées', () => {
    expect(timeAgo('2026-12-11T11:59:55Z', now)).toBe("à l'instant");
    expect(timeAgo('2026-12-11T11:59:30Z', now)).toBe('il y a 30 s');
    expect(timeAgo('2026-12-11T11:55:00Z', now)).toBe('il y a 5 min');
    expect(timeAgo('2026-12-11T09:00:00Z', now)).toBe('il y a 3 h');
    expect(timeAgo('2026-12-08T12:00:00Z', now)).toBe('il y a 3 j');
    expect(timeAgo('pas une date', now)).toBe('');
    expect(timeAgo('2026-12-11T12:00:30Z', now)).toBe("à l'instant");
  });
  it('extrait le nom du dossier', () => {
    expect(folderName('/home/dev/projview')).toBe('projview');
    expect(folderName('/home/dev/projview/')).toBe('projview');
    expect(folderName('C:\\Users\\dev\\site')).toBe('site');
    expect(folderName('')).toBe('(dossier inconnu)');
  });
  it('montre la branche d’un worktree', () => {
    const wt = '/home/dev/p/.claude/worktrees/bridge-x';
    expect(placeName({ cwd: wt, branch: 'phase-10', worktree: true })).toBe('phase-10');
    expect(placeName({ cwd: wt, branch: '', worktree: true })).toBe('bridge-x');
    expect(placeName({ cwd: '/home/dev/p', branch: 'main' })).toBe('p');
  });
  it('raccourcit identifiants et modèles', () => {
    expect(shortId('00000000-0000-4000-8000-000000000011')).toBe('00000000');
    expect(modelName('claude-haiku-5-5')).toBe('haiku-5-5');
  });
  it('traduit les types et motifs', () => {
    expect(eventLabel('PermissionRequest')).toBe('Permission demandée');
    expect(eventLabel('Inconnu')).toBe('Inconnu');
    expect(reasonLabel('permission')).toBe('Permission demandée');
    expect(reasonLabel(undefined)).toBe('Action attendue');
  });
  it("affiche l'heure", () => {
    expect(clock('2026-12-11T12:34:56Z')).toMatch(/^\d{2}:\d{2}:\d{2}$/);
    expect(clock('x')).toBe('');
  });
});
