// Lien vers la session dans Claude ou ChatGPT (phase 13).
//
// Les deux applications iPhone déclarent ces adresses comme liens universels :
// depuis projview installé sur l'écran d'accueil, elles ouvrent l'application.
// Le fragment « no_universal_links », prévu par claude.ai, garde le lien dans
// le navigateur. ChatGPT n'a pas de page web pour un fil Codex local : son
// adresse ouvre l'application, sur téléphone comme sur ordinateur.

const REMOTE = /^session_[A-Za-z0-9]{10,64}$/;
const THREAD = /^codex-([0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})$/i;

/**
 * Vrai si projview est ouvert comme application installée.
 * @param {any} [win]
 */
export function isStandalone(win = globalThis) {
  return (
    win.navigator?.standalone === true || !!win.matchMedia?.('(display-mode: standalone)')?.matches
  );
}

/**
 * Lien vers la session dans son application d'origine, ou null si elle n'en a
 * pas (terminal sans Remote Control, identifiant inattendu).
 * @param {{ id: string, remote_id?: string }} session
 * @param {boolean} [app] vrai pour ouvrir l'application plutôt que le site
 * @returns {{ href: string, label: string } | null}
 */
export function externalLink(session, app = false) {
  const thread = THREAD.exec(session.id)?.[1];
  if (thread) {
    return {
      href: `https://chatgpt.com/codex/open-app?codex_thread_id=${thread}`,
      label: 'Ouvrir dans ChatGPT',
    };
  }
  const remote = session.remote_id ?? '';
  if (session.id.startsWith('codex-') || !REMOTE.test(remote)) return null;
  return {
    href: `https://claude.ai/code/${remote}${app ? '' : '#no_universal_links'}`,
    label: 'Ouvrir dans Claude',
  };
}
