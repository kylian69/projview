// Couleurs et réglages communs des graphiques, lus dans les variables CSS
// (elles changent entre le mode clair et le mode sombre).

/** @param {string} name */
export function css(name) {
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim();
}

export function axisCommon() {
  const muted = css('--muted');
  const line = css('--line');
  return {
    axisLine: { lineStyle: { color: line } },
    axisTick: { show: false },
    axisLabel: { color: muted, fontSize: 11 },
    splitLine: { lineStyle: { color: line, width: 1 } },
  };
}

export function tooltipBase() {
  return {
    confine: true,
    backgroundColor: css('--card'),
    borderColor: css('--line'),
    textStyle: { color: css('--text'), fontSize: 12 },
  };
}

/** @param {string} s */
export function escapeHtml(s) {
  return String(s ?? '').replace(
    /[&<>"']/g,
    (c) =>
      /** @type {Record<string, string>} */ ({
        '&': '&amp;',
        '<': '&lt;',
        '>': '&gt;',
        '"': '&quot;',
        "'": '&#39;',
      })[c],
  );
}

/**
 * Suit le thème et la largeur d'un graphique : appelle redraw au changement de
 * mode clair/sombre, resize au changement de taille. Rend la fonction d'arrêt.
 * @param {HTMLElement[]} els
 * @param {() => void} resize
 * @param {() => void} redraw
 */
export function watchChart(els, resize, redraw) {
  const observer = new ResizeObserver(resize);
  for (const el of els) observer.observe(el);
  const scheme = window.matchMedia('(prefers-color-scheme: dark)');
  scheme.addEventListener('change', redraw);
  return () => {
    observer.disconnect();
    scheme.removeEventListener('change', redraw);
  };
}

/**
 * Encre lisible sur un fond : noir ou blanc selon la luminance relative.
 * @param {string} hex couleur #rrggbb
 */
export function inkFor(hex) {
  const m = /^#?([0-9a-f]{6})$/i.exec(hex.trim());
  if (!m) return '#16181d';
  const n = parseInt(m[1], 16);
  const lin = (/** @type {number} */ c) => {
    const v = c / 255;
    return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
  };
  const l = 0.2126 * lin((n >> 16) & 255) + 0.7152 * lin((n >> 8) & 255) + 0.0722 * lin(n & 255);
  // Contraste avec le blanc contre contraste avec le quasi-noir.
  return 1.05 / (l + 0.05) >= (l + 0.05) / 0.0588 ? '#ffffff' : '#16181d';
}

const dayFmt = new Intl.DateTimeFormat('fr-FR', { day: 'numeric', month: 'short' });
const hourFmt = new Intl.DateTimeFormat('fr-FR', { hour: '2-digit', minute: '2-digit' });

/**
 * Formateur d'axe du temps : les heures si l'intervalle tient en deux jours,
 * sinon les dates (évite « 11 déc. » répété sur tout l'axe).
 * @param {number} span durée affichée, en millisecondes
 */
export function timeAxisLabel(span) {
  const fmt = span < 2 * 86400_000 ? hourFmt : dayFmt;
  return (/** @type {number} */ v) => fmt.format(new Date(v));
}
