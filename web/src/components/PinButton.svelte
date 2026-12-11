<script>
  import { togglePin } from '../lib/live.svelte.js';

  /** @type {{ session: any, onchange?: (s: any) => void }} */
  let { session, onchange } = $props();
  let busy = $state(false);
  const pinned = $derived(!!session.pinned_at);

  async function toggle(/** @type {MouseEvent} */ e) {
    e.preventDefault();
    e.stopPropagation();
    if (busy) return;
    busy = true;
    const s = await togglePin(session);
    busy = false;
    onchange?.(s);
  }
</script>

<button
  class="pin"
  class:on={pinned}
  aria-pressed={pinned}
  aria-label={pinned ? 'Désépingler la session' : 'Épingler la session'}
  title={pinned ? 'Désépingler' : 'Épingler'}
  disabled={busy}
  onclick={toggle}
>
  <svg viewBox="0 0 24 24" width="20" height="20" aria-hidden="true">
    <path
      d="M15 3l6 6-2.5 1-3.5 3.5L14 19l-3-3-5 5-1-1 5-5-3-3 5.5-1L16 7.5 17 5z"
      fill={pinned ? 'currentColor' : 'none'}
      stroke="currentColor"
      stroke-width="1.6"
      stroke-linejoin="round"
    />
  </svg>
</button>

<style>
  .pin {
    display: inline-grid;
    place-items: center;
    width: 44px;
    height: 44px;
    padding: 0;
    border: 0;
    border-radius: 999px;
    background: none;
    color: var(--muted);
    cursor: pointer;
  }
  .pin.on {
    color: var(--link);
  }
  .pin:hover {
    background: var(--muted-bg);
  }
  .pin:disabled {
    opacity: 0.6;
  }
</style>
