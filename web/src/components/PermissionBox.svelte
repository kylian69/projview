<script>
  import { flushSync } from 'svelte';
  import { isCodex } from '../lib/permissions.js';
  import { live, respondPermission } from '../lib/live.svelte.js';
  import {
    pendingFor,
    pinComplete,
    remainingLabel,
    requestPatch,
    requestText,
  } from '../lib/permissions.js';

  /** @type {{ session: any, now: number }} */
  let { session, now } = $props();
  /** @type {'' | 'allow' | 'deny'} */
  let choice = $state('');
  let selected = $state('');
  let busy = $state(false);
  // PIN exigé pour autoriser (D40) ; jamais gardé au-delà de la réponse.
  let pin = $state('');
  let pinError = $state('');
  /** @type {HTMLInputElement | undefined} */
  let pinInput = $state();
  const noPin = $derived(live.permissionPin === false);
  const p = $derived(pendingFor(live.permissions, session.id, now));
  const patch = $derived(p ? requestPatch(p) : null);
  const text = $derived(p && !patch ? requestText(p) : '');

  /** @param {MouseEvent} e */
  function stop(e) {
    e.preventDefault();
    e.stopPropagation();
  }

  /** @param {MouseEvent} e @param {'' | 'allow' | 'deny'} c */
  function pick(e, c) {
    stop(e);
    selected = p?.id;
    choice = c;
    pin = '';
    pinError = '';
    // Le champ apparaît puis reçoit le curseur dans le même geste : sur iPhone,
    // le clavier ne s'ouvre que si le focus est donné pendant le tap.
    if (c === 'allow') {
      flushSync();
      pinInput?.focus();
    }
  }

  /** @param {MouseEvent} e */
  async function confirm(e) {
    stop(e);
    if (!p || selected !== p.id || !choice || busy) return;
    if (choice === 'allow' && !pinComplete(pin)) return;
    busy = true;
    const r = await respondPermission(p, choice, choice === 'allow' ? pin : '');
    busy = false;
    pin = '';
    pinError = r.error;
    if (!r.error) choice = '';
    else if (choice === 'allow') {
      flushSync();
      pinInput?.focus();
    }
  }

  /** @param {Event} e */
  function onPin(e) {
    const el = /** @type {HTMLInputElement} */ (e.currentTarget);
    pin = el.value.replace(/[^0-9]/g, '').slice(0, 6);
    el.value = pin;
  }
</script>

{#if p}
  <div class="perm" role="group" aria-label="Demande d'autorisation">
    <p class="head">
      <strong>Autorisation demandée</strong>
      <span class="small">{p.tool} · encore {remainingLabel(p, now)}</span>
    </p>
    {#if isCodex(session.id)}
      <p class="note small">Codex · {p.machine} · <bdi>{p.cwd}</bdi></p>
      <p class="note small">Sans réponse, Codex demandera confirmation dans le terminal.</p>
    {/if}
    {#if text}<code class="cmd">{text}</code>{/if}
    {#if patch}
      <ul class="files small">
        {#each patch.files as f (f)}<li class="mono">{f}</li>{/each}
      </ul>
      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      <div class="cmd patch" role="region" aria-label="Patch complet" tabindex="0">
        {#each patch.lines as l, i (i)}<div class={l.kind}>{l.text || '\u00a0'}</div>{/each}
      </div>
    {/if}
    {#if !choice || selected !== p.id}
      <div class="actions">
        <button type="button" class="allow" disabled={noPin} onclick={(e) => pick(e, 'allow')}>
          Autoriser
        </button>
        <button type="button" class="deny" onclick={(e) => pick(e, 'deny')}>Refuser</button>
      </div>
      {#if noPin}
        <p class="small note">
          Aucun PIN n'est configuré sur le serveur : réponds dans le terminal.
        </p>
      {/if}
    {:else}
      {#if choice === 'allow'}
        <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
        <label class="pin" onclick={(e) => e.stopPropagation()}>
          <span class="small">Code PIN</span>
          <input
            bind:this={pinInput}
            type="password"
            inputmode="numeric"
            autocomplete="one-time-code"
            pattern="[0-9]*"
            maxlength="6"
            value={pin}
            oninput={onPin}
            onkeydown={(e) => {
              if (e.key === 'Enter') confirm(/** @type {any} */ (e));
            }}
            disabled={busy}
            aria-invalid={pinError ? 'true' : undefined}
          />
        </label>
      {/if}
      {#if pinError}<p class="small error" role="alert">{pinError}</p>{/if}
      <div class="actions">
        <button
          type="button"
          class={choice}
          disabled={busy || (choice === 'allow' && !pinComplete(pin))}
          onclick={confirm}
        >
          {choice === 'allow' ? "Confirmer l'autorisation" : 'Confirmer le refus'}
        </button>
        <button type="button" disabled={busy} onclick={(e) => pick(e, '')}>Annuler</button>
      </div>
    {/if}
  </div>
{/if}

<style>
  .perm {
    display: grid;
    gap: 0.45rem;
    padding: 0.55rem 0.7rem;
    border-radius: 0.6rem;
    background: var(--waiting-bg);
    color: var(--waiting-fg);
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    gap: 0.2rem 0.6rem;
    align-items: baseline;
    justify-content: space-between;
    margin: 0;
  }
  .cmd {
    display: block;
    padding: 0.35rem 0.5rem;
    border-radius: 0.4rem;
    background: var(--card);
    color: var(--text);
    font-size: 0.85rem;
    white-space: pre-wrap;
    word-break: break-all;
    max-height: 8rem;
    overflow: auto;
  }
  .files {
    margin: 0;
    padding-left: 1.1rem;
    overflow-wrap: anywhere;
  }
  .patch {
    max-height: 50vh;
    font-family: ui-monospace, monospace;
  }
  .patch .add {
    background: var(--idle-bg);
  }
  .patch .del {
    background: var(--error-bg);
  }
  .patch .head {
    font-weight: 600;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  button {
    min-height: 44px;
    padding: 0 1rem;
    border: 1px solid currentColor;
    border-radius: 999px;
    background: var(--card);
    color: inherit;
    font: inherit;
    font-weight: 600;
    cursor: pointer;
  }
  button.allow {
    background: var(--waiting-fg);
    border-color: var(--waiting-fg);
    color: var(--card);
  }
  button.deny {
    color: var(--error-fg);
    border-color: var(--error-fg);
  }
  button:disabled {
    opacity: 0.6;
  }
  .pin {
    display: grid;
    gap: 0.2rem;
    max-width: 12rem;
  }
  .pin input {
    min-height: 44px;
    padding: 0 0.7rem;
    border: 1px solid currentColor;
    border-radius: 0.5rem;
    background: var(--card);
    color: var(--text);
    font: inherit;
    font-size: 1.2rem;
    letter-spacing: 0.4em;
  }
  .note,
  .error {
    overflow-wrap: anywhere;
    margin: 0;
  }
  .error {
    color: var(--error-fg);
    font-weight: 600;
  }
</style>
