<script>
  import { stateInfo } from '../lib/format.js';

  /** @type {{ state: string, large?: boolean }} */
  let { state, large = false } = $props();
  const info = $derived(stateInfo(state));
</script>

<span class="badge tone-{info.tone}" class:large>{info.label}</span>

<style>
  .badge {
    display: inline-block;
    padding: 0.2rem 0.6rem;
    border-radius: 999px;
    font-weight: 650;
    font-size: 0.85rem;
    white-space: nowrap;
  }
  .large {
    font-size: 1.35rem;
    padding: 0.45rem 1rem;
  }
  .tone-waiting {
    background: var(--waiting-bg);
    color: var(--waiting-fg);
    box-shadow: inset 0 0 0 2px var(--waiting-strong);
  }
  .tone-working {
    background: var(--working-bg);
    color: var(--working-fg);
  }
  .tone-idle {
    background: var(--idle-bg);
    color: var(--idle-fg);
  }
  .tone-error {
    background: var(--error-bg);
    color: var(--error-fg);
  }
  .tone-paused {
    background: var(--paused-bg);
    color: var(--paused-fg);
  }
  .tone-muted {
    background: var(--muted-bg);
    color: var(--muted-fg);
  }
</style>
