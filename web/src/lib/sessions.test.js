import { describe, expect, it } from 'vitest';
import {
  feedRows,
  mergeEvents,
  oldestId,
  sortSessions,
  applySession,
  splitSessions,
  todoCount,
  toolDuration,
  touchesTasks,
  upsertSession,
} from './sessions.js';

const now = Date.parse('2026-12-11T12:00:00Z');
const s = (id, state, last = '2026-12-11T11:59:00Z') => ({ id, state, last_event_at: last });

describe('sessions', () => {
  it('ajoute ou remplace une session reçue', () => {
    const list = [s('a', 'idle'), s('b', 'working')];
    expect(upsertSession(list, s('b', 'waiting')).map((x) => x.state)).toEqual(['idle', 'waiting']);
    expect(upsertSession(list, s('c', 'working')).map((x) => x.id)).toEqual(['c', 'a', 'b']);
    expect(list[1].state).toBe('working'); // pas de mutation
  });

  it("met en tête ce qui attend une action, puis l'activité récente", () => {
    const list = [
      s('idle', 'idle', '2026-12-11T11:59:50Z'),
      s('old', 'working', '2026-12-11T11:00:00Z'), // silencieuse
      s('work2', 'working', '2026-12-11T11:58:00Z'),
      s('work1', 'working', '2026-12-11T11:59:00Z'),
      s('wait', 'waiting', '2026-12-11T11:40:00Z'),
      s('fin', 'closed'),
    ];
    expect(sortSessions(list, now).map((x) => x.id)).toEqual([
      'wait',
      'work1',
      'work2',
      'idle',
      'old',
      'fin',
    ]);
    const { open, closed } = splitSessions(list, now);
    expect(open).toHaveLength(5);
    expect(closed.map((x) => x.id)).toEqual(['fin']);
  });

  it('retire une session fermée depuis plus de 24 h une fois désépinglée', () => {
    const old = { ...s('v', 'closed'), ended_at: '2026-12-08T10:00:00Z' };
    const list = [s('a', 'idle'), { ...old, pinned_at: '2026-12-11T09:00:00Z' }];
    expect(applySession(list, old, now).map((x) => x.id)).toEqual(['a']);
    expect(applySession(list, { ...old, pinned_at: 'x' }, now)).toHaveLength(2);
    const recent = { ...s('r', 'closed'), ended_at: '2026-12-11T10:00:00Z' };
    expect(applySession(list, recent, now)).toHaveLength(3);
  });

  it('met les épinglées à part, la dernière épinglée en tête', () => {
    const list = [
      s('a', 'working'),
      { ...s('b', 'closed', '2026-12-08T10:00:00Z'), pinned_at: '2026-12-11T09:00:00Z' },
      { ...s('c', 'idle'), pinned_at: '2026-12-11T10:00:00Z' },
      s('d', 'closed'),
    ];
    const { pinned, open, closed } = splitSessions(list, now);
    expect(pinned.map((x) => x.id)).toEqual(['c', 'b']);
    expect(open.map((x) => x.id)).toEqual(['a']);
    expect(closed.map((x) => x.id)).toEqual(['d']);
  });

  it('compte les sessions à traiter', () => {
    expect(todoCount([s('a', 'waiting'), s('b', 'error'), s('c', 'working')], now)).toBe(2);
    // Une attente ancienne reste… silencieuse, donc plus « à traiter ».
    expect(todoCount([s('a', 'waiting', '2026-12-11T10:00:00Z')], now)).toBe(0);
  });
});

describe('fil des événements', () => {
  const e = (id, ts, type = 'PreToolUse', tool = '') => ({ id, session_id: 'x', ts, type, tool });

  it('fusionne sans doublon et replace les retards à leur heure', () => {
    const feed = [e(3, '2026-12-11T11:00:03Z'), e(2, '2026-12-11T11:00:02Z')];
    const late = e(9, '2026-12-11T11:00:01Z'); // arrivé après, mais plus ancien
    const merged = mergeEvents(feed, [
      e(3, '2026-12-11T11:00:03Z'),
      late,
      e(10, '2026-12-11T11:00:04Z'),
    ]);
    expect(merged.map((x) => x.id)).toEqual([10, 3, 2, 9]);
    expect(oldestId(merged)).toBe(2);
    expect(oldestId([])).toBe(Infinity);
  });

  it('repère les événements qui changent les tâches', () => {
    expect(touchesTasks(e(1, '', 'TaskCreated'))).toBe(true);
    expect(touchesTasks(e(1, '', 'PostToolUse', 'TaskUpdate'))).toBe(true);
    expect(touchesTasks(e(1, '', 'PostToolUse', 'Bash'))).toBe(false);
    expect(touchesTasks(e(1, '', 'PreToolUse', 'TaskUpdate'))).toBe(false);
  });
});

describe('feedRows', () => {
  /** @returns {any} */
  const ev = (id, ts, type, tool = '', tid = '', summary = '') => ({
    id,
    session_id: 'x',
    type,
    ts: `2026-12-11T11:00:${ts}Z`,
    tool,
    summary,
    content: tid ? { tool_use_id: tid } : {},
  });
  // Du plus récent au plus ancien, comme mergeEvents.
  const feed = [
    ev(7, '30', 'Stop'),
    ev(6, '20', 'PostToolUseFailure', 'Bash', 't2'),
    ev(5, '12', 'PreToolUse', 'Bash', 't2', 'npm test'),
    ev(4, '11', 'PreToolUse', 'Read', 't3', 'a.js'),
    ev(3, '10', 'PostToolUse', 'Edit', 't1'),
    ev(2, '09', 'PreToolUse', 'Edit', 't1', 'b.js'),
    ev(1, '01', 'UserPromptSubmit'),
  ];

  it('fusionne appel et résultat par tool_use_id', () => {
    const rows = feedRows(feed);
    expect(rows.map((r) => r.key)).toEqual([7, 5, 4, 2, 1]);
    const bash = rows[1];
    expect(bash.status).toBe('fail');
    expect(bash.ms).toBe(8000);
    expect(bash.e.summary).toBe('npm test');
    expect(rows[2].status).toBe('running');
    expect(rows[3]).toMatchObject({ status: 'ok', ms: 1000 });
  });

  it('garde un résultat dont l’appel n’est pas chargé', () => {
    const rows = feedRows(feed.slice(0, 2));
    expect(rows.map((r) => [r.key, r.status])).toEqual([
      [7, undefined],
      [6, 'fail'],
    ]);
  });

  it('filtre les prompts, erreurs et attentes', () => {
    const rows = feedRows([...feed, ev(0, '00', 'PermissionRequest', 'Bash')], true);
    expect(rows.map((r) => r.key)).toEqual([5, 1, 0]);
  });

  it('écrit les durées', () => {
    expect(toolDuration(850)).toBe('850 ms');
    expect(toolDuration(12_400)).toBe('12 s');
    expect(toolDuration(185_000)).toBe('3 min 05');
  });
});
