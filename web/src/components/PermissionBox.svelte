<script>
  import { live, respondPermission } from '../lib/live.svelte.js';
  import { pendingFor, remainingLabel, requestText } from '../lib/permissions.js';

  /** @type {{ session: any, now: number }} */
  let { session, now } = $props();
  /** @type {'' | 'allow' | 'deny'} */
  let choice = $state('');
  let busy = $state(false);
  const p = $derived(pendingFor(live.permissions, session.id, now));
  const text = $derived(p ? requestText(p) : '');

  /** @param {MouseEvent} e */
  function stop(e) {
    e.preventDefault();
    e.stopPropagation();
  }

  /** @param {MouseEvent} e @param {'' | 'allow' | 'deny'} c */
  function pick(e, c) {
    stop(e);
    choice = c;
  }

  /** @param {MouseEvent} e */
  async function confirm(e) {
    stop(e);
    if (!p || !choice || busy) return;
    busy = true;
    await respondPermission(p, choice);
    busy = false;
    choice = '';
  }
</script>

{#if p}
  <div class="perm" role="group" aria-label="Demande d'autorisation">
    <p class="head">
      <strong>Autorisation demandée</strong>
      <span class="small">{p.tool} · encore {remainingLabel(p, now)}</span>
    </p>
    {#if text}<code class="cmd">{text}</code>{/if}
    {#if !choice}
      <div class="actions">
        <button type="button" class="allow" onclick={(e) => pick(e, 'allow')}>Autoriser</button>
        <button type="button" class="deny" onclick={(e) => pick(e, 'deny')}>Refuser</button>
      </div>
    {:else}
      <div class="actions">
        <button type="button" class={choice} disabled={busy} onclick={confirm}>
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
</style>
