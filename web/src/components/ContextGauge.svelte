<script>
  import { isCodex } from '../lib/permissions.js';
  import {
    tokenTotal,
    formatCost,
    formatPct,
    formatTokens,
    gaugeLevel,
    gaugeWidth,
  } from '../lib/usage.js';

  /** @type {{ session: any, large?: boolean }} */
  let { session, large = false } = $props();
  const pct = $derived(session.context_pct);
  const info = $derived(gaugeLevel(pct));
  const hasCost = $derived(session.messages > 0 && session.cost_unknown !== session.messages);
  const codex = $derived(isCodex(session.id) && session.messages > 0);
  const detail = $derived.by(() => {
    if (!session.context_limit) return 'Fenêtre de contexte inconnue';
    let t = `${formatTokens(session.context_tokens)} / ${formatTokens(session.context_limit)} tokens`;
    if (session.context_estimated) return `${t} (fenêtre estimée)`;
    if (session.context_window && session.context_window !== session.context_limit) {
      t += ` (seuil d'auto-compaction ; fenêtre du modèle ${formatTokens(session.context_window)})`;
    }
    return t;
  });
</script>

{#if pct != null || hasCost || codex}
  <div class="gauge level-{info.level}" class:large>
    <div class="row">
      <span class="label">
        Contexte <strong>{formatPct(pct)}</strong>
        {#if large}<span class="muted">· {info.label}</span>{/if}
      </span>
      {#if codex}<span class="cost" title="Consommation cumulée">
          {formatTokens(tokenTotal(session))} tokens{#if hasCost}
            · <span title="Équivalent au tarif API">{formatCost(session.cost_usd)}</span>{/if}
        </span>{:else if hasCost}<span class="cost" title="Équivalent au tarif API">
          {formatCost(session.cost_usd)}
        </span>{/if}
    </div>
    <div
      class="track"
      role="meter"
      aria-label="Contexte occupé"
      aria-valuemin="0"
      aria-valuemax="100"
      aria-valuenow={pct == null ? undefined : Math.round(pct)}
      aria-valuetext={pct == null ? 'inconnu' : `${formatPct(pct)}, ${info.label}`}
    >
      <div class="fill" style:width="{gaugeWidth(pct)}%"></div>
    </div>
    {#if large}
      <p class="small muted">{detail}</p>
    {/if}
  </div>
{/if}

<style>
  .gauge {
    display: grid;
    gap: 0.25rem;
  }
  .row {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    gap: 0.5rem;
    font-size: 0.85rem;
  }
  .large .row {
    font-size: 1rem;
  }
  .cost {
    font-variant-numeric: tabular-nums;
  }
  .track {
    height: 6px;
    border-radius: 3px;
    background: var(--gauge-track);
    overflow: hidden;
  }
  .large .track {
    height: 10px;
    border-radius: 5px;
  }
  .fill {
    height: 100%;
    border-radius: inherit;
    background: var(--gauge-ok);
    transition: width 0.3s ease;
  }
  .level-warn .fill {
    background: var(--gauge-warn);
  }
  .level-high .fill {
    background: var(--gauge-high);
  }
  .level-high strong {
    color: var(--error-fg);
  }
  p {
    margin: 0;
  }
</style>
