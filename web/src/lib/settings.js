// Réglages des sons, gardés dans le navigateur (D30). Fonctions pures, testées.

export const STORAGE_KEY = 'projview.sons.v1';

/** Sons disponibles (synthétisés par lib/sounds.js). */
export const SOUND_NAMES = ['carillon', 'bip', 'goutte', 'cloche'];

/** Événements qui peuvent jouer un son, dans l'ordre d'affichage. */
export const KINDS = /** @type {const} */ (['turn', 'wait', 'context']);

/** @type {Record<string, string>} */
export const KIND_LABELS = {
  turn: 'Fin du tour',
  wait: "Attente d'une action",
  context: 'Seuil de contexte',
};

/**
 * @typedef {{ enabled: boolean, sound: string }} KindSetting
 * @typedef {{ enabled: boolean, start: string, end: string }} Quiet
 * @typedef {{
 *   kinds: Record<string, KindSetting>,
 *   volume: number,
 *   quiet: Quiet,
 *   scope: 'all' | 'pinned',
 * }} Settings
 */

/** @returns {Settings} */
export function defaults() {
  return {
    kinds: {
      turn: { enabled: true, sound: 'goutte' },
      wait: { enabled: true, sound: 'carillon' },
      context: { enabled: true, sound: 'cloche' },
    },
    volume: 60,
    quiet: { enabled: false, start: '22:00', end: '07:30' },
    scope: 'all',
  };
}

const HHMM = /^([01]\d|2[0-3]):[0-5]\d$/;

/**
 * Valide des réglages lus (JSON quelconque) : toute valeur invalide est
 * remplacée par sa valeur par défaut.
 * @param {any} raw
 * @returns {Settings}
 */
export function normalize(raw) {
  const d = defaults();
  if (!raw || typeof raw !== 'object') return d;
  for (const k of KINDS) {
    const r = raw.kinds?.[k];
    if (r && typeof r === 'object') {
      if (typeof r.enabled === 'boolean') d.kinds[k].enabled = r.enabled;
      if (SOUND_NAMES.includes(r.sound)) d.kinds[k].sound = r.sound;
    }
  }
  if (Number.isFinite(raw.volume)) d.volume = Math.min(100, Math.max(0, Math.round(raw.volume)));
  const q = raw.quiet;
  if (q && typeof q === 'object') {
    if (typeof q.enabled === 'boolean') d.quiet.enabled = q.enabled;
    if (HHMM.test(q.start)) d.quiet.start = q.start;
    if (HHMM.test(q.end)) d.quiet.end = q.end;
  }
  if (raw.scope === 'pinned' || raw.scope === 'all') d.scope = raw.scope;
  return d;
}

/**
 * @param {Pick<Storage, 'getItem'>} [storage]
 * @returns {Settings}
 */
export function loadSettings(storage = globalThis.localStorage) {
  try {
    return normalize(JSON.parse(storage?.getItem(STORAGE_KEY) ?? 'null'));
  } catch {
    return defaults();
  }
}

/**
 * @param {Settings} s
 * @param {Pick<Storage, 'setItem'>} [storage]
 */
export function saveSettings(s, storage = globalThis.localStorage) {
  try {
    storage?.setItem(STORAGE_KEY, JSON.stringify(normalize(s)));
  } catch {
    // navigation privée ou quota : réglages gardés pour la page seulement
  }
}

/** @param {string} hhmm */
const minutes = (hhmm) => Number(hhmm.slice(0, 2)) * 60 + Number(hhmm.slice(3, 5));

/**
 * Vrai si l'heure locale de date est dans les heures de silence. La plage
 * peut passer minuit (22:00 → 07:30) ; début inclus, fin exclue.
 * @param {Date} date
 * @param {Quiet} quiet
 */
export function inQuiet(date, quiet) {
  if (!quiet.enabled) return false;
  const m = date.getHours() * 60 + date.getMinutes();
  const a = minutes(quiet.start);
  const b = minutes(quiet.end);
  if (a === b) return false;
  return a < b ? m >= a && m < b : m >= a || m < b;
}

/**
 * Son à jouer pour un changement d'état reçu en direct, ou null. Une session
 * inconnue jusque-là (chargement, resynchronisation) ne joue rien.
 * @param {any} before session précédente (undefined si inconnue)
 * @param {any} after session reçue
 * @param {Settings} cfg
 * @param {number} threshold seuil de contexte du serveur, en % (0 : aucun)
 * @returns {'turn' | 'wait' | 'context' | null}
 */
export function soundFor(before, after, cfg, threshold) {
  if (!before || !after) return null;
  if (cfg.scope === 'pinned' && !after.pinned_at) return null;
  /** @type {('turn' | 'wait' | 'context')[]} */
  const hits = [];
  if (after.state === 'waiting' && before.state !== 'waiting') hits.push('wait');
  if (
    threshold > 0 &&
    typeof after.context_pct === 'number' &&
    after.context_pct >= threshold &&
    (typeof before.context_pct !== 'number' || before.context_pct < threshold)
  )
    hits.push('context');
  if (before.state === 'working' && after.state === 'idle') hits.push('turn');
  return hits.find((k) => cfg.kinds[k]?.enabled) ?? null;
}

/** Délai pendant lequel un même son n'est pas rejoué (rafales). */
export const REPLAY_MS = 3000;

/**
 * Anti-rafale : renvoie vrai et note l'heure si le son peut être joué.
 * @param {Record<string, number>} last dernières lectures par événement
 * @param {string} kind
 * @param {number} now
 */
export function allowReplay(last, kind, now) {
  if (last[kind] !== undefined && now - last[kind] < REPLAY_MS) return false;
  last[kind] = now;
  return true;
}
