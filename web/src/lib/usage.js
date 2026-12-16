// Contexte et consommation : formats et préparation des courbes (fonctions pures, testées).

const nf1 = new Intl.NumberFormat('fr-FR', { maximumFractionDigits: 1 });

/**
 * Nombre de tokens court : 950, 34,5 k, 1,2 M.
 * @param {number | null | undefined} n
 */
export function formatTokens(n) {
  if (n == null || !Number.isFinite(n)) return '—';
  const a = Math.abs(n);
  if (a >= 1e6) return `${nf1.format(n / 1e6)} M`;
  if (a >= 1e3) return `${nf1.format(n / 1e3)} k`;
  return String(Math.round(n));
}

/**
 * Coût en dollars : 0,0096 $ → « 0,01 $ », 12,3 → « 12,30 $ », < 0,01 → « < 0,01 $ ».
 * @param {number | null | undefined} usd
 */
export function formatCost(usd) {
  if (usd == null || !Number.isFinite(usd)) return '—';
  if (usd > 0 && usd < 0.005) return '< 0,01 $';
  return `${usd.toLocaleString('fr-FR', { minimumFractionDigits: 2, maximumFractionDigits: 2 })} $`;
}

/**
 * Pourcentage arrondi : 9 %, 82 %.
 * @param {number | null | undefined} pct
 */
export function formatPct(pct) {
  if (pct == null || !Number.isFinite(pct)) return '—';
  return `${Math.round(pct)} %`;
}

/** Seuils de la jauge (en %). */
export const GAUGE_WARN = 70;
export const GAUGE_HIGH = 85;

/**
 * Niveau de la jauge, avec un libellé pour ne pas dépendre de la seule couleur.
 * @param {number | null | undefined} pct
 * @returns {{ level: 'none' | 'ok' | 'warn' | 'high', label: string }}
 */
export function gaugeLevel(pct) {
  if (pct == null || !Number.isFinite(pct)) return { level: 'none', label: 'inconnu' };
  if (pct >= GAUGE_HIGH) return { level: 'high', label: 'presque plein' };
  if (pct >= GAUGE_WARN) return { level: 'warn', label: 'se remplit' };
  return { level: 'ok', label: 'confortable' };
}

/**
 * Largeur de la barre, bornée à 0–100.
 * @param {number | null | undefined} pct
 */
export function gaugeWidth(pct) {
  if (pct == null || !Number.isFinite(pct)) return 0;
  return Math.max(0, Math.min(100, pct));
}

/**
 * Prépare les courbes : contexte de la conversation principale et coût cumulé
 * (tous messages, sous-agents compris), compactions en repères.
 * @param {{ points: any[], compactions: any[] }} series
 */
export function prepareSeries(series) {
  const points = series?.points ?? [];
  /** @type {[number, number][]} */
  const cost = [];
  /** @type {[number, number][]} */
  const main = [];
  let subagentMessages = 0;
  for (const p of points) {
    const t = Date.parse(p.ts);
    if (!Number.isFinite(t)) continue;
    cost.push([t, p.cum_cost]);
    if (p.sidechain) subagentMessages++;
    else main.push([t, p.context]);
  }
  const compactions = (series?.compactions ?? [])
    .map((c) => ({
      t: Date.parse(c.ts),
      label: c.trigger === 'auto' ? 'compaction auto' : 'compaction',
      pre: c.pre_tokens,
      post: c.post_tokens,
    }))
    .filter((c) => Number.isFinite(c.t))
    .sort((a, b) => a.t - b.t);
  return { context: breakContext(main, compactions), cost, compactions, subagentMessages };
}

/**
 * Graduation de l'axe du coût : assez de décimales pour que deux graduations
 * ne s'affichent pas pareil sur une petite session (0,005 $, 0,010 $…).
 * @param {number} v
 * @param {number} max coût maximal de la série
 */
export function axisCost(v, max) {
  const d = max < 0.1 ? 3 : 2;
  return `${v.toLocaleString('fr-FR', { minimumFractionDigits: d, maximumFractionDigits: d })} $`;
}

/** Pause au-delà de laquelle la courbe du contexte est interrompue. */
export const CONTEXT_GAP_MS = 60 * 60 * 1000;

/**
 * Coupe la courbe du contexte (point nul) à chaque compaction et après une
 * longue pause : sans cela, une droite relierait l'avant et l'après, et la
 * chute de la compaction paraîtrait étalée sur des heures. La compaction
 * ajoute le contexte qu'elle a vu (pre) avant la coupure.
 * @param {[number, number][]} main points triés de la conversation principale
 * @param {{ t: number, pre: number }[]} compactions triées
 * @returns {[number, number | null][]}
 */
function breakContext(main, compactions) {
  /** @type {[number, number | null][]} */
  const out = [];
  let ci = 0;
  /** @type {number | null} */
  let last = null;
  const push = (/** @type {number} */ t, /** @type {number | null} */ v) => {
    if (v !== null && last !== null && t - last > CONTEXT_GAP_MS) out.push([last + 1, null]);
    out.push([t, v]);
    last = v === null ? null : t;
  };
  for (const [t, v] of main) {
    while (ci < compactions.length && compactions[ci].t <= t) {
      const c = compactions[ci++];
      if (Number.isFinite(c.pre) && c.pre > 0) push(c.t, c.pre);
      push(c.t, null);
    }
    push(t, v);
  }
  while (ci < compactions.length) {
    const c = compactions[ci++];
    if (Number.isFinite(c.pre) && c.pre > 0) push(c.t, c.pre);
  }
  return out;
}

/**
 * Heure de remise à zéro d'un quota (secondes Unix) : « 14:00 » ou « lun. 09:00 ».
 * @param {number | undefined} epoch
 * @param {number} now
 */
export function resetLabel(epoch, now) {
  if (!epoch) return '';
  const d = new Date(epoch * 1000);
  const hm = d.toLocaleTimeString('fr-FR', { hour: '2-digit', minute: '2-digit' });
  if (epoch * 1000 - now < 20 * 3600 * 1000) return hm;
  return `${d.toLocaleDateString('fr-FR', { weekday: 'short' })} ${hm}`;
}

/**
 * Instantané de barre d'état, s'il existe.
 * @param {any} session
 * @returns {any | null}
 */
export function statusOf(session) {
  return session?.status && typeof session.status === 'object' ? session.status : null;
}

/** Les compteurs de projview ne se recouvrent pas. @param {any} session */
export function tokenTotal(session) {
  return (
    (session.tokens_in ?? 0) +
    (session.tokens_out ?? 0) +
    (session.cache_read ?? 0) +
    (session.cache_write ?? 0)
  );
}
