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
  const context = [];
  /** @type {[number, number][]} */
  const cost = [];
  let subagentMessages = 0;
  for (const p of points) {
    const t = Date.parse(p.ts);
    if (!Number.isFinite(t)) continue;
    cost.push([t, p.cum_cost]);
    if (p.sidechain) subagentMessages++;
    else context.push([t, p.context]);
  }
  const compactions = (series?.compactions ?? [])
    .map((c) => ({
      t: Date.parse(c.ts),
      label: c.trigger === 'auto' ? 'compaction auto' : 'compaction',
      pre: c.pre_tokens,
      post: c.post_tokens,
    }))
    .filter((c) => Number.isFinite(c.t));
  return { context, cost, compactions, subagentMessages };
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
