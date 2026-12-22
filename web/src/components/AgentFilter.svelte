<script>
  // Tous / Claude Code / Codex (phase 12).
  import { AGENTS } from '../lib/agents.js';

  /** @type {{ value: string, onchange: (agent: string) => void }} */
  let { value, onchange } = $props();
  const choices = [{ key: '', label: 'Tous' }, ...AGENTS];
</script>

<div class="agents" role="group" aria-label="Agent">
  {#each choices as a (a.key)}
    <button
      type="button"
      class:on={value === a.key}
      aria-pressed={value === a.key}
      onclick={() => onchange(a.key)}
    >
      {a.label}
    </button>
  {/each}
</div>

<style>
  .agents {
    display: flex;
    flex-wrap: wrap;
    gap: 0.35rem;
  }
  button {
    font: inherit;
    font-size: 0.85rem;
    min-height: 44px;
    padding: 0 0.8rem;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: transparent;
    color: inherit;
    cursor: pointer;
  }
  button.on {
    background: var(--muted-bg);
    border-color: currentColor;
    font-weight: 600;
  }
</style>
