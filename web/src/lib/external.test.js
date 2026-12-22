import { describe, expect, it } from 'vitest';
import { externalLink, isStandalone } from './external.js';

const claude = {
  id: '4d2c1b0a-9f8e-4d7c-b6a5-4f3e2d1c0b9a',
  remote_id: 'session_01ExempleAbCdEfGhIj',
};
const codex = { id: 'codex-019b2a7e-5c4d-7e10-8f3a-2b6c9d0e1f23' };

describe('externalLink', () => {
  it('ouvre Claude sur le web depuis un navigateur, dans l’application sinon', () => {
    expect(externalLink(claude)).toEqual({
      href: 'https://claude.ai/code/session_01ExempleAbCdEfGhIj#no_universal_links',
      label: 'Ouvrir dans Claude',
    });
    expect(externalLink(claude, true)?.href).toBe(
      'https://claude.ai/code/session_01ExempleAbCdEfGhIj',
    );
  });

  it('ouvre un fil Codex par la page de ChatGPT', () => {
    for (const app of [false, true]) {
      expect(externalLink(codex, app)).toEqual({
        href: 'https://chatgpt.com/codex/open-app?codex_thread_id=019b2a7e-5c4d-7e10-8f3a-2b6c9d0e1f23',
        label: 'Ouvrir dans ChatGPT',
      });
    }
  });

  it('ne propose rien sans identifiant sûr', () => {
    expect(externalLink({ id: claude.id })).toBeNull();
    expect(externalLink({ id: claude.id, remote_id: 'session_a/../../x?y' })).toBeNull();
    expect(externalLink({ id: claude.id, remote_id: `${claude.remote_id}#x` })).toBeNull();
    expect(externalLink({ id: 'codex-essai&target=x' })).toBeNull();
    expect(externalLink({ id: 'codex-essai', remote_id: claude.remote_id })).toBeNull();
  });
});

describe('isStandalone', () => {
  it('reconnaît une application installée', () => {
    expect(isStandalone({ navigator: { standalone: true } })).toBe(true);
    expect(isStandalone({ navigator: {}, matchMedia: () => ({ matches: true }) })).toBe(true);
    expect(isStandalone({ navigator: {}, matchMedia: () => ({ matches: false }) })).toBe(false);
    expect(isStandalone({})).toBe(false);
  });
});
