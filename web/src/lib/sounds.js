// Sons fabriqués dans la page (D30) : chaque son est synthétisé en WAV (PCM
// 16 bits) puis joué par un élément <audio>, sans fichier à fournir.
//
// Pourquoi <audio> et pas Web Audio : sur iPhone, Web Audio est coupé quand le
// téléphone est en mode silencieux, pas un élément <audio>. iOS ignore aussi
// la propriété volume d'un élément : le volume est donc intégré aux
// échantillons. Enfin Safari ne laisse jouer un élément qu'après un premier
// appui : unlock() le démarre une fois (son muet) dans un geste, puis le même
// élément est réutilisé pour tous les sons.

export const RATE = 22050;

/**
 * Notes de chaque son : fréquence (Hz), départ (s), durée (s), forme d'onde,
 * fréquence d'arrivée facultative (glissando).
 * @typedef {{ f: number, t: number, d: number, type: 'sine' | 'square' | 'triangle', to?: number }} Note
 * @type {Record<string, Note[]>}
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

/** @param {string} type @param {number} phase cycles écoulés */
function wave(type, phase) {
  const x = phase - Math.floor(phase);
  if (type === 'square') return x < 0.5 ? 1 : -1;
  if (type === 'triangle') return 4 * Math.abs(x - 0.5) - 1;
  return Math.sin(2 * Math.PI * x);
}

/**
 * Échantillons d'un son, entre -1 et 1 (volume compris, de 0 à 100).
 * @param {string} name
 * @param {number} volume
 * @returns {Float32Array}
 */
export function synth(name, volume) {
  const voice = VOICES[name] ?? [];
  const end = voice.reduce((m, n) => Math.max(m, n.t + n.d), 0) + 0.05;
  const out = new Float32Array(Math.ceil(end * RATE));
  // Volume perçu : courbe quadratique, plafonnée pour rester discret.
  const peak = 0.5 * (Math.min(100, Math.max(0, volume)) / 100) ** 2;
  for (const n of voice) {
    const level = (n.type === 'square' ? peak / 3 : peak) / Math.max(1, voice.length * 0.6);
    const start = Math.floor(n.t * RATE);
    const len = Math.floor(n.d * RATE);
    let phase = 0;
    for (let i = 0; i < len && start + i < out.length; i++) {
      const p = i / len;
      const f = n.to ? n.f * (n.to / n.f) ** p : n.f;
      phase += f / RATE;
      // Attaque de 10 ms, puis décroissance exponentielle.
      const attack = Math.min(1, i / (0.01 * RATE));
      const env = attack * Math.exp(-5 * p);
      out[start + i] += level * env * wave(n.type, phase);
    }
  }
  return out;
}

/**
 * Fichier WAV mono 16 bits.
 * @param {Float32Array} samples
 * @returns {Uint8Array}
 */
export function wav(samples) {
  const buf = new ArrayBuffer(44 + samples.length * 2);
  const v = new DataView(buf);
  const str = (/** @type {number} */ o, /** @type {string} */ s) => {
    for (let i = 0; i < s.length; i++) v.setUint8(o + i, s.charCodeAt(i));
  };
  str(0, 'RIFF');
  v.setUint32(4, 36 + samples.length * 2, true);
  str(8, 'WAVE');
  str(12, 'fmt ');
  v.setUint32(16, 16, true);
  v.setUint16(20, 1, true); // PCM
  v.setUint16(22, 1, true); // mono
  v.setUint32(24, RATE, true);
  v.setUint32(28, RATE * 2, true);
  v.setUint16(32, 2, true);
  v.setUint16(34, 16, true);
  str(36, 'data');
  v.setUint32(40, samples.length * 2, true);
  for (let i = 0; i < samples.length; i++) {
    const s = Math.max(-1, Math.min(1, samples[i]));
    v.setInt16(44 + i * 2, Math.round(s * 32767), true);
  }
  return new Uint8Array(buf);
}

/** @type {HTMLAudioElement | undefined} */
let el;
let ready = false;
/** @type {Map<string, string>} */
const urls = new Map();

function element() {
  if (!el && typeof Audio !== 'undefined') {
    el = new Audio();
    el.preload = 'auto';
  }
  return el;
}

/** @param {string} name @param {number} volume */
function urlFor(name, volume) {
  const key = `${name}:${volume}`;
  let u = urls.get(key);
  if (!u) {
    const blob = new Blob([/** @type {BlobPart} */ (wav(synth(name, volume)))], {
      type: 'audio/wav',
    });
    u = URL.createObjectURL(blob);
    urls.set(key, u);
  }
  return u;
}

/** Safari 17+ : session audio « lecture », jouée même en mode silencieux. */
function playbackSession() {
  const nav = /** @type {any} */ (globalThis.navigator);
  if (nav?.audioSession && nav.audioSession.type !== 'playback') {
    try {
      nav.audioSession.type = 'playback';
    } catch {
      // ancienne version : sans effet
    }
  }
}

/** Vrai quand le navigateur laisse jouer un son (après un premier appui). */
export function unlocked() {
  return ready;
}

/** Débloque le son ; à appeler dans un gestionnaire d'appui ou de clic. */
export function unlock() {
  playbackSession();
  const a = element();
  if (!a || ready) return;
  a.src = urlFor('silence', 0);
  a.play().then(
    () => (ready = true),
    () => {},
  );
}

/**
 * Joue un son au volume donné (0 à 100). Sans effet si le son est bloqué.
 * @param {string} name
 * @param {number} volume
 */
export function play(name, volume) {
  const a = element();
  if (!a || !VOICES[name] || volume <= 0) return false;
  playbackSession();
  a.src = urlFor(name, volume);
  a.currentTime = 0;
  a.play().then(
    () => (ready = true),
    () => {},
  );
  return true;
}
