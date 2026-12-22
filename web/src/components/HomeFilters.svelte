<script>
  // Recherche, filtres et tri de « Toutes les conversations » (phase 12).
  import AgentFilter from './AgentFilter.svelte';
  import { stateInfo } from '../lib/format.js';
  import { activeCount, filterChoices, isDefault, SORTS, STATE_FILTERS } from '../lib/home.js';

  /** @type {{ filters: import('../lib/home.js').HomeFilters, sessions: any[], onreset: () => void }} */
  let { filters = $bindable(), sessions, onreset } = $props();
  const choices = $derived(filterChoices(sessions, filters));
  const active = $derived(activeCount(filters));
  // Le titre est toujours visible ; le reste se déplie.
  const hidden = $derived(active - (filters.q.trim() ? 1 : 0));
</script>

<div class="bar-row">
  <label class="sr" for="home-q">Rechercher par titre</label>
  <input
    id="home-q"
    type="search"
    placeholder="Rechercher par titre…"
    autocomplete="off"
    enterkeyhint="search"
    maxlength="200"
    bind:value={filters.q}
  />
</div>
<details class="filters">
  <summary>Filtrer et trier{hidden > 0 ? ` (${hidden})` : ''}</summary>
  <div class="body">
    <AgentFilter value={filters.agent} onchange={(a) => (filters.agent = a)} />
    <div class="grid">
      <label class="small">
        Projet
        <select bind:value={filters.project}>
          <option value="">Tous</option>
          {#each choices.projects as p (p.key)}<option value={p.key}>{p.label}</option>{/each}
        </select>
      </label>
      <label class="small">
        État
        <select bind:value={filters.state}>
          <option value="">Tous</option>
          {#each STATE_FILTERS as k (k)}<option value={k}>{stateInfo(k).label}</option>{/each}
        </select>
      </label>
      <label class="small">
        Machine
        <select bind:value={filters.machine}>
          <option value="">Toutes</option>
          {#each choices.machines as m (m)}<option value={m}>{m}</option>{/each}
        </select>
      </label>
      <label class="small">
        Trier par
        <select bind:value={filters.sort}>
          {#each SORTS as o (o.key)}<option value={o.key}>{o.label}</option>{/each}
        </select>
      </label>
    </div>
    <label class="check">
      <input type="checkbox" bind:checked={filters.unread} /> Notification non lue
    </label>
  </div>
</details>
{#if !isDefault(filters)}
  <p class="active small">
    <span class="muted">
      {active > 0
        ? `${active} filtre${active > 1 ? 's' : ''} actif${active > 1 ? 's' : ''} · `
        : ''}tri : {SORTS.find((o) => o.key === filters.sort)?.label.toLowerCase()}
    </span>
    <button type="button" onclick={onreset}>Réinitialiser</button>
  </p>
{/if}

<style>
  .sr {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip: rect(0 0 0 0);
  }
  input[type='search'],
  select {
    width: 100%;
    min-height: 44px;
    font: inherit;
    /* 16 px au moins : sinon iOS zoome au focus. */
    font-size: 1rem;
    padding: 0 0.6rem;
    border: 1px solid var(--line);
    border-radius: 10px;
    background: var(--card);
    color: var(--text);
  }
  summary {
    cursor: pointer;
    min-height: 44px;
    display: list-item;
    line-height: 44px;
    color: var(--muted);
  }
  .body {
    display: grid;
    gap: 0.6rem;
    padding-bottom: 0.6rem;
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(9.5rem, 1fr));
    gap: 0.6rem;
  }
  .grid label {
    display: grid;
    gap: 0.2rem;
    color: var(--muted);
  }
  .check {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-height: 44px;
  }
  .check input {
    width: 1.2rem;
    height: 1.2rem;
  }
  .active {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.3rem 0.8rem;
    margin: 0 0 0.6rem;
  }
  .active button {
    min-height: 44px;
    padding: 0 0.9rem;
    border: 1px solid var(--line);
    border-radius: 10px;
    background: var(--card);
    color: var(--text);
  }
</style>
