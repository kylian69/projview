// Sons synthétisés avec Web Audio (D30) : aucun fichier audio.
// Safari sur iPhone n'autorise le son qu'après un geste de l'utilisateur :
// unlock() est appelé au premier appui sur la page.

/**
 * Notes de chaque son : fréquence (Hz), départ (s), durée (s), forme d'onde.
 * @type {Record<string, { f: number, t: number, d: number, type: OscillatorType, to?: number }[]>}
 */
export const VOICES = {
  carillon: [
    { f: 784, t: 0, d: 0.5, type: 'sine' },
    { f: 1047, t: 0.16, d: 0.7, type: 'sine' },
  ],
  bip: [
    { f: 880, t: 0, d: 0.12, type: 'square' },
    { f: 880, t: 0.18, d: 0.12, type: 'square' },
  ],
  goutte: [{ f: 1400, t: 0, d: 0.25, type: 'sine', to: 500 }],
  cloche: [
    { f: 523, t: 0, d: 1.2, type: 'triangle' },
    { f: 1046, t: 0, d: 0.8, type: 'sine' },
    { f: 1568, t: 0, d: 0.5, type: 'sine' },
  ],
};

/** @type {AudioContext | undefined} */
let ctx;

function context() {
  if (!ctx) {
    const AC =
      globalThis.AudioContext ?? /** @type {any} */ (globalThis).webkitAudioContext ?? undefined;
    if (!AC) return undefined;
    ctx = new AC();
  }
  return ctx;
}

/** Vrai quand le navigateur laisse jouer un son (après un premier appui). */
export function unlocked() {
  return ctx?.state === 'running';
}

/** Débloque le son ; à appeler dans un gestionnaire d'appui ou de clic. */
export function unlock() {
  const c = context();
  if (!c) return;
  if (c.state === 'suspended') c.resume().catch(() => {});
  // Un son muet très court : nécessaire à iOS pour ouvrir la sortie audio.
  const g = c.createGain();
  g.gain.value = 0;
  g.connect(c.destination);
  const o = c.createOscillator();
  o.connect(g);
  o.start();
  o.stop(c.currentTime + 0.01);
}

/**
 * Joue un son au volume donné (0 à 100). Sans effet si le son est bloqué.
 * @param {string} name
 * @param {number} volume
 */
export function play(name, volume) {
  const c = context();
  const voice = VOICES[name];
  if (!c || !voice || volume <= 0) return false;
  if (c.state === 'suspended') c.resume().catch(() => {});
  // Volume perçu : courbe quadratique, plafonnée pour rester discret.
  const peak = 0.35 * (volume / 100) ** 2;
  const t0 = c.currentTime + 0.02;
  for (const n of voice) {
    const o = c.createOscillator();
    const g = c.createGain();
    o.type = n.type;
    o.frequency.setValueAtTime(n.f, t0 + n.t);
    if (n.to) o.frequency.exponentialRampToValueAtTime(n.to, t0 + n.t + n.d);
    const level = n.type === 'square' ? peak / 3 : peak;
    g.gain.setValueAtTime(0.0001, t0 + n.t);
    g.gain.exponentialRampToValueAtTime(level, t0 + n.t + 0.01);
    g.gain.exponentialRampToValueAtTime(0.0001, t0 + n.t + n.d);
    o.connect(g);
    g.connect(c.destination);
    o.start(t0 + n.t);
    o.stop(t0 + n.t + n.d + 0.05);
  }
  return true;
}
