<script>
  import { toggleAutoresume } from '../lib/live.svelte.js';
  import { pauseInfo } from '../lib/pause.js';

  /** @type {{ session: any, now: number, onchange?: (s: any) => void }} */
  let { session, now, onchange } = $props();
  let busy = $state(false);
  const info = $derived(pauseInfo(session, now));

  async function toggle(/** @type {MouseEvent} */ e) {
    e.preventDefault();
    e.stopPropagation();
    if (busy || !info) return;
    busy = true;
    const s = await toggleAutoresume(session, info.cancelled);
    busy = false;
    onchange?.(s);
  }
</script>

{#if info}
  <div class="pause">
    <span>{info.text}</span>
    {#if info.canToggle}
      <button type="button" disabled={busy} onclick={toggle}>
        {info.cancelled ? 'Reprendre automatiquement' : 'Annuler la reprise'}
      </button>
    {/if}
  </div>
{/if}

<style>
  .pause {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    align-items: center;
    justify-content: space-between;
    padding: 0.5rem 0.7rem;
    border-radius: 0.6rem;
    background: var(--paused-bg);
    color: var(--paused-fg);
    font-weight: 600;
  }
  button {
    min-height: 44px;
    padding: 0 0.9rem;
    border: 1px solid currentColor;
    border-radius: 999px;
    background: var(--card);
    color: inherit;
    font: inherit;
    cursor: pointer;
  }
  button:disabled {
    opacity: 0.6;
  }
</style>
