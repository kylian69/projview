// Préparation des données des projets (fonctions pures, testées).
import { effectiveState } from './format.js';

/**
 * @typedef {{ id: number, name: string, registered: boolean, stack: any,
 *   last_activity_at: string, checked: number, total: number, [k: string]: any }} Project
 */

/**
 * Liste des technologies d'un projet (le serveur la rend en JSON brut).
 * @param {any} stack
 * @returns {string[]}
 */
export function stackOf(stack) {
  if (Array.isArray(stack)) return stack.filter((s) => typeof s === 'string');
  if (typeof stack === 'string') {
    try {
      return stackOf(JSON.parse(stack));
    } catch {
      return [];
    }
  }
  return [];
}

/**
 * Pourcentage entier des cases cochées, ou null sans case.
 * @param {number} checked
 * @param {number} total
 */
export function progressPct(checked, total) {
  if (!total || total <= 0) return null;
  return Math.round((100 * Math.min(checked, total)) / total);
}

/**
 * Sessions actives d'un projet d'après le flux en direct (ni fermées ni silencieuses).
 * @param {any[]} sessions
 * @param {number} projectId
 * @param {number} now
 */
export function activeSessionsOf(sessions, projectId, now) {
  return sessions.filter((s) => {
    if (s.project_id !== projectId) return false;
    const st = effectiveState(s, now);
    return st !== 'closed' && st !== 'silent';
  });
}

/**
 * Sépare les projets enregistrés (lancés avec la commande projview) des autres
 * dépôts vus par le hook, et trie chaque groupe par dernière activité, en
 * tenant compte des sessions reçues en direct.
 * @param {Project[]} projects
 * @param {any[]} sessions
 * @param {number} now
 */
export function splitProjects(projects, sessions, now) {
  const rows = projects.map((p) => {
    let last = p.last_activity_at ?? '';
    for (const s of sessions) {
      if (s.project_id === p.id && s.last_event_at > last) last = s.last_event_at;
    }
    return { ...p, last_activity_at: last, active: activeSessionsOf(sessions, p.id, now).length };
  });
  rows.sort((a, b) => b.last_activity_at.localeCompare(a.last_activity_at) || a.id - b.id);
  return {
    registered: rows.filter((p) => p.registered),
    others: rows.filter((p) => !p.registered),
  };
}

/**
 * Parts des langages : les plus présents, puis « Autres » au-delà de max - 1.
 * @param {{ name: string, files: number }[] | undefined} langs
 * @param {number} [max]
 * @returns {{ name: string, files: number, pct: number, other?: boolean }[]}
 */
export function languageShares(langs, max = 5) {
  const list = (langs ?? []).filter((l) => l.files > 0).sort((a, b) => b.files - a.files);
  const total = list.reduce((n, l) => n + l.files, 0);
  if (total === 0) return [];
  const head = list.length > max ? list.slice(0, max - 1) : list;
  const rest = list.slice(head.length).reduce((n, l) => n + l.files, 0);
  const out = head.map((l) => ({ name: l.name, files: l.files, pct: (100 * l.files) / total }));
  if (rest > 0) out.push({ name: 'Autres', files: rest, pct: (100 * rest) / total, other: true });
  return out;
}

/**
 * Regroupe les sections de cases à cocher par fichier, dans l'ordre reçu
 * (les fichiers de plan d'abord, comme le client les a rangés).
 * @param {{ file: string, title?: string, done: number, total: number, items?: any[] }[] | undefined} sections
 */
export function groupSections(sections) {
  /** @type {Map<string, { file: string, done: number, total: number, sections: any[] }>} */
  const byFile = new Map();
  for (const s of sections ?? []) {
    let g = byFile.get(s.file);
    if (!g) {
      g = { file: s.file, done: 0, total: 0, sections: [] };
      byFile.set(s.file, g);
    }
    g.done += s.done;
    g.total += s.total;
    g.sections.push({ ...s, items: s.items ?? [] });
  }
  return [...byFile.values()];
}

/**
 * Points d'avancement (en %) d'une racine, sans les répétitions consécutives.
 * La courbe n'a de sens qu'à partir de deux points différents.
 * @param {{ ts: string, machine: string, root: string, checked: number, total: number }[] | undefined} points
 * @param {{ machine: string, path: string } | undefined} root
 * @returns {[number, number][]}
 */
export function progressCurve(points, root) {
  if (!root) return [];
  /** @type {[number, number][]} */
  const out = [];
  let prev = '';
  const mine = (points ?? [])
    .filter((p) => p.machine === root.machine && p.root === root.path && p.total > 0)
    .sort((a, b) => a.ts.localeCompare(b.ts));
  for (const p of mine) {
    const key = `${p.checked}/${p.total}`;
    if (key === prev) continue;
    prev = key;
    const t = Date.parse(p.ts);
    if (!Number.isNaN(t)) out.push([t, Math.round((1000 * p.checked) / p.total) / 10]);
  }
  return out.length >= 2 ? out : [];
}

/** Hauteur minimale d'une session sur la frise, en millisecondes affichables. */
const MIN_SESSION_MS = 60_000;

/**
 * Données de la frise : les commits en points, les sessions en barres.
 * @param {{ commits?: any[], sessions?: any[] } | null | undefined} t
 * @param {number} now
 */
export function prepareTimeline(t, now) {
  const commits = (t?.commits ?? [])
    .map((c) => ({
      t: Date.parse(c.ts),
      hash: c.hash,
      subject: c.subject,
      files: c.files ?? 0,
      session: c.session_id ?? '',
    }))
    .filter((c) => !Number.isNaN(c.t))
    .sort((a, b) => a.t - b.t);
  const sessions = (t?.sessions ?? [])
    .map((s) => {
      const start = Date.parse(s.start);
      let end = Date.parse(s.end);
      const open = s.state !== 'closed' && s.state !== 'silent';
      if (open) end = Math.max(end || start, now);
      if (Number.isNaN(end) || end < start) end = start;
      return {
        id: s.id,
        title: s.title || '',
        start,
        end: Math.max(end, start + MIN_SESSION_MS),
        state: s.state,
        machine: s.machine,
        model: s.model ?? '',
        cost: s.cost_usd ?? 0,
        open,
        row: 0,
      };
    })
    .filter((s) => !Number.isNaN(s.start))
    .sort((a, b) => a.start - b.start);
  const rows = packRows(sessions);
  // Commit relié à sa session (F4) : rangée de la session sur la frise.
  /** @type {Map<string, number>} */
  const rowOf = new Map(sessions.map((s) => [s.id, s.row]));
  const links = commits
    .filter((c) => c.session && rowOf.has(c.session))
    .map((c) => ({ t: c.t, row: /** @type {number} */ (rowOf.get(c.session)) }));
  const times = [...commits.map((c) => c.t), ...sessions.flatMap((s) => [s.start, s.end])];
  const min = times.length ? Math.min(...times) : now;
  const max = times.length ? Math.max(...times) : now;
  return { commits, sessions, rows, min, max, links };
}

/** Nombre maximal de rangées pour les sessions qui se chevauchent. */
export const MAX_ROWS = 3;

/**
 * Range les sessions qui se chevauchent sur des rangées distinctes (la
 * première libre), MAX_ROWS au plus : au-delà, elles partagent la dernière.
 * Ajoute le champ row à chaque session et rend le nombre de rangées.
 * @param {{ start: number, end: number, row?: number }[]} sessions triées par début
 */
export function packRows(sessions) {
  /** @type {number[]} fin de la dernière session de chaque rangée */
  const ends = [];
  for (const s of sessions) {
    let r = ends.findIndex((e) => e <= s.start);
    if (r < 0) r = ends.length < MAX_ROWS ? ends.length : MAX_ROWS - 1;
    ends[r] = Math.max(ends[r] ?? 0, s.end);
    s.row = r;
  }
  return Math.max(1, ends.length);
}

/**
 * Lignes de la vue en tableau de la frise, les plus récentes d'abord.
 * @param {ReturnType<typeof prepareTimeline>} tl
 * @param {number} [limit]
 */
export function timelineRows(tl, limit = 50) {
  const rows = [
    ...tl.commits.map((c) => ({
      kind: 'commit',
      t: c.t,
      key: 'c' + c.hash,
      label: c.subject,
      ref: c.hash,
    })),
    ...tl.sessions.map((s) => ({
      kind: 'session',
      t: s.start,
      key: 's' + s.id,
      label: s.title || '(sans titre)',
      ref: s.id,
    })),
  ];
  return rows.sort((a, b) => b.t - a.t).slice(0, limit);
}

/**
 * Seuils d'activité de la carte du dépôt : 0 puis quatre classes jusqu'au maximum.
 * @param {number} max
 * @returns {number[]} bornes hautes des classes 1 à 4
 */
export function activityBins(max) {
  if (max <= 0) return [];
  if (max <= 4) return Array.from({ length: max }, (_, i) => i + 1);
  return [1, 2, 3, 4].map((i) => Math.ceil((max * i) / 4));
}

/**
 * Classe d'activité (0 = aucune modification en 30 jours).
 * @param {number} recent
 * @param {number[]} bins
 */
export function activityClass(recent, bins) {
  if (!recent || recent <= 0) return 0;
  const i = bins.findIndex((b) => recent <= b);
  return i < 0 ? bins.length : i + 1;
}

/**
 * Arbre de la carte du dépôt à partir des dossiers à plat (chaque fichier est
 * compté dans un seul dossier, coupé à trois niveaux). Les fichiers posés
 * directement dans un dossier qui a aussi des sous-dossiers deviennent une
 * case « (fichiers) ».
 * @param {{ path: string, files: number, recent?: number, bytes?: number }[] | undefined} dirs
 */
export function repoTree(dirs) {
  /** @typedef {{ name: string, path: string, value: number, recent: number, own: number, ownRecent: number, children: Map<string, any> }} Node */
  /** @returns {Node} */
  const node = (/** @type {string} */ name, /** @type {string} */ path) => ({
    name,
    path,
    value: 0,
    recent: 0,
    own: 0,
    ownRecent: 0,
    children: new Map(),
  });
  const root = node('/', '');
  let maxRecent = 0;
  for (const d of dirs ?? []) {
    if (!d || d.files <= 0) continue;
    const recent = d.recent ?? 0;
    let cur = root;
    const parts = d.path ? d.path.split('/') : [];
    let path = '';
    for (const p of parts) {
      path = path ? `${path}/${p}` : p;
      let next = cur.children.get(p);
      if (!next) {
        next = node(p, path);
        cur.children.set(p, next);
      }
      cur = next;
    }
    cur.own += d.files;
    cur.ownRecent += recent;
  }
  /** @param {Node} n @returns {any} */
  const out = (n) => {
    const kids = [...n.children.values()].map(out);
    if (kids.length > 0 && n.own > 0) {
      kids.push({ name: '(fichiers)', path: n.path, value: n.own, recent: n.ownRecent, own: true });
    }
    if (kids.length === 0) {
      maxRecent = Math.max(maxRecent, n.ownRecent);
      return { name: n.name, path: n.path, value: n.own, recent: n.ownRecent };
    }
    for (const k of kids) if (k.own) maxRecent = Math.max(maxRecent, k.recent);
    kids.sort((a, b) => b.value - a.value);
    const value = kids.reduce((s, k) => s + k.value, 0);
    const recent = kids.reduce((s, k) => s + k.recent, 0);
    return { name: n.name, path: n.path, value, recent, children: kids };
  };
  const tree = out(root);
  const children = tree.children ?? (tree.value > 0 ? [{ ...tree, name: '(racine)' }] : []);
  return { children, maxRecent };
}

/**
 * Teinte (0 à 4) d'une classe d'activité. Avec moins de quatre classes, on
 * garde les teintes foncées pour l'activité la plus forte.
 * @param {number} cls
 * @param {number[]} bins
 */
export function activityStep(cls, bins) {
  return bins.length < 4 && cls > 0 ? cls + (4 - bins.length) : cls;
}

/**
 * Légende de la carte du dépôt : « aucune », puis une entrée par classe.
 * @param {number[]} bins
 */
export function activityLegend(bins) {
  return [{ step: 0, label: 'aucune' }].concat(
    bins.map((b, i) => {
      const lo = i === 0 ? 1 : bins[i - 1] + 1;
      return { step: activityStep(i + 1, bins), label: lo >= b ? `${b}` : `${lo}–${b}` };
    }),
  );
}
