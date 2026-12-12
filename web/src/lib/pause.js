// Pause après une limite d'usage et reprise automatique (D32). Fonctions pures.

/**
 * Durée lisible jusqu'à une échéance : « dans 2 h 10 », « dans 12 min ».
 * @param {number} ms
 */
export function untilLabel(ms) {
  const m = Math.max(1, Math.ceil(ms / 60000));
  if (m < 60) return `dans\u00a0${m}\u00a0min`;
  const h = Math.floor(m / 60);
  const r = m % 60;
  return r ? `dans\u00a0${h}\u00a0h\u00a0${String(r).padStart(2, '0')}` : `dans\u00a0${h}\u00a0h`;
}

/** @param {number} t */
const hhmm = (t) => new Date(t).toLocaleTimeString('fr-FR', { hour: '2-digit', minute: '2-digit' });

/**
 * Ce qu'il faut afficher pour une session en pause, ou null.
 * @param {any} s session (state, limited_until, resume_at, autoresume_cancelled, resumes)
 * @param {number} now
 * @returns {null | { text: string, planned: boolean, cancelled: boolean, canToggle: boolean }}
 */
export function pauseInfo(s, now) {
  if (!s || s.state !== 'limited') return null;
  const until = Date.parse(s.limited_until ?? '');
  const resumeAt = Date.parse(s.resume_at ?? '');
  const cancelled = !!s.autoresume_cancelled;
  const planned = !Number.isNaN(resumeAt);
  const lifted = Number.isNaN(until) ? '' : `limite levée à ${hhmm(until)}`;
  let text;
  if (planned && !cancelled) {
    text =
      resumeAt > now
        ? `Reprise automatique à ${hhmm(resumeAt)} (${untilLabel(resumeAt - now)})`
        : 'Reprise automatique imminente';
  } else if (cancelled) {
    text = 'Reprise automatique annulée' + (lifted ? ` · ${lifted}` : '');
  } else {
    text = lifted
      ? `Limite d'usage atteinte · ${lifted}, pas de reprise automatique prévue`
      : "Limite d'usage atteinte, pas de reprise automatique prévue";
  }
  return { text, planned, cancelled, canToggle: planned || cancelled };
}
