<script>
  import { onMount, untrack } from 'svelte';
  import AgentFilter from './AgentFilter.svelte';
  import { api, AuthError } from '../lib/api.js';
  import {
    groupByDay,
    HISTORY_PERIODS,
    historyHref,
    historyQuery,
    KIND_LABEL,
    KINDS,
    parseHistoryFilters,
    splitSnippet,
  } from '../lib/history.js';
  import { live } from '../lib/live.svelte.js';
  import { sessionHref } from '../lib/router.js';
  import { formatDuration } from '../lib/stats.js';
  import { formatCost } from '../lib/usage.js';

  /** @type {{ query: string }} */
  let { query } = $props();

  // Les filtres vivent ici ; l'adresse est réécrite sans nouvel historique de navigation.
  // Lecture unique voulue : App.svelte recrée la page quand l'adresse change
  // ({#key route.query}).
  let f = $state(parseHistoryFilters(untrack(() => query)));
  let text = $state(f.q);
  /** @type {any[]} */
  let sessions = $state([]);
  let next = $state('');
  let loading = $state(false);
  let loaded = $state(false);
  let error = $state('');
  let seq = 0;

  async function load(/** @type {boolean} */ more = false) {
    const mine = ++seq;
    loading = true;
    try {
      const q = historyQuery(f, new Date(), more ? next : '');
      const r = await api(`/api/history${q ? `?${q}` : ''}`);
      if (mine !== seq) return;
      sessions = more ? [...sessions, ...r.sessions] : r.sessions;
      next = r.next ?? '';
      error = '';
      loaded = true;
    } catch (e) {
      if (mine !== seq) return;
      if (e instanceof AuthError) live.auth = 'needed';
      error = e instanceof Error ? e.message : String(e);
    } finally {
      if (mine === seq) loading = false;
    }
  }

  function apply() {
    history.replaceState(null, '', historyHref(f));
    load();
  }

  /** @type {ReturnType<typeof setTimeout> | undefined} */
  let timer;
  function onInput() {
    clearTimeout(timer);
    timer = setTimeout(() => {
      f.q = text;
      apply();
    }, 250);
  }

  /** @param {string} k */
  function toggleKind(k) {
    f.kinds = f.kinds.includes(k) ? f.kinds.filter((x) => x !== k) : [...f.kinds, k];
    // Garder l'ordre des pastilles.
    f.kinds = KINDS.map((x) => x.key).filter((x) => f.kinds.includes(x));
    apply();
  }

  onMount(() => {
    load();
    return () => clearTimeout(timer);
  });

  const searching = $derived(f.q.trim() !== '');
  const days = $derived(groupByDay(sessions, new Date()));
  const projects = $derived(
    [...(live.projects ?? [])].sort((/** @type {any} */ a, /** @type {any} */ b) =>
      a.name.localeCompare(b.name, 'fr'),
    ),
  );
  const hm = (/** @type {string} */ iso) =>
    new Date(iso).toLocaleTimeString('fr-FR', { hour: '2-digit', minute: '2-digit' });
</script>

<a class="back" href="#/">← Accueil</a>
<h2>Historique</h2>

<form class="search" role="search" onsubmit={(e) => e.preventDefault()}>
  <label for="history-q" class="sr">Rechercher</label>
  <input
    id="history-q"
    type="search"
    placeholder="Prompt, commande, fichier…"
    autocomplete="off"
    enterkeyhint="search"
    maxlength="200"
    bind:value={text}
    oninput={onInput}
  />
</form>

<div class="filters">
  <AgentFilter
    value={f.agent ?? ''}
    onchange={(a) => {
      f.agent = a;
      apply();
    }}
  />
  <div class="chips" role="group" aria-label="Types">
    {#each KINDS as k (k.key)}
      <button
        type="button"
        class="chip"
        class:on={f.kinds.includes(k.key)}
        aria-pressed={f.kinds.includes(k.key)}
        onclick={() => toggleKind(k.key)}
      >
        {k.label}
      </button>
    {/each}
  </div>
  <div class="row">
    <label class="small">
      <span class="sr">Projet</span>
      <select
        value={f.project}
        onchange={(e) => {
          f.project = e.currentTarget.value;
          apply();
        }}
      >
        <option value="">Tous les projets</option>
        {#each projects as p (p.id)}<option value={String(p.id)}>{p.name}</option>{/each}
        <option value="none">Hors projet</option>
      </select>
    </label>
    <label class="small">
      <span class="sr">Période</span>
      <select
        value={f.period}
        onchange={(e) => {
          f.period = e.currentTarget.value;
          apply();
        }}
      >
        {#each HISTORY_PERIODS as p (p.key)}
          <option value={p.key}>{p.key ? `${p.label} derniers` : 'Toute la période'}</option>
        {/each}
      </select>
    </label>
  </div>
</div>

{#if error}<p class="card error small">Erreur : {error}</p>{/if}

{#if !loaded}
  <p class="muted">Chargement…</p>
{:else}
  <div class="results" class:dim={loading} aria-live="polite">
    {#if !sessions.length}
      <p class="muted">
        {searching ? `Rien trouvé pour « ${f.q.trim()} ».` : 'Aucune session sur la période.'}
      </p>
    {/if}
    {#if !searching && f.kinds.length}
      <p class="small muted">Les types ne filtrent que la recherche.</p>
    {/if}
    {#each days as d (d.day)}
      <h3>{d.label}</h3>
      {#each d.sessions as s (s.id)}
        <article class="card session">
          <a class="title" href={sessionHref(s.id)}>{s.title || 'Session sans titre'}</a>
          <p class="meta small muted">
            {hm(s.at)} · {s.agent === 'codex' ? 'Codex · ' : ''}{s.project_name || 'hors projet'} · {s.machine}{s.cost_usd
              ? ` · ${formatCost(s.cost_usd)}`
              : ''}{s.prompts
              ? ` · ${s.prompts} prompt${s.prompts > 1 ? 's' : ''}`
              : ''}{s.working_seconds >= 60
              ? ` · ${formatDuration(s.working_seconds)} de travail`
              : ''}{s.imported ? ' · importée' : ''}
          </p>
          {#if s.matches?.length}
            <ul class="matches">
              {#each s.matches as m, i (i)}
                <li>
                  <span class="kind small">{KIND_LABEL[m.kind] ?? m.kind}</span>
                  <span class="snippet" class:mono={m.kind === 'command' || m.kind === 'file'}>
                    {#each splitSnippet(m.snippet) as part, j (j)}{#if part.hit}<mark>
                          {part.text}
                        </mark>{:else}{part.text}{/if}{/each}
                  </span>
                  {#if m.count > 1}<span class="small muted">×{m.count}</span>{/if}
                </li>
              {/each}
            </ul>
            {#if s.match_count > s.matches.length}
              <p class="small muted more">
                et {s.match_count - s.matches.length} autre{s.match_count - s.matches.length > 1
                  ? 's'
                  : ''} passage{s.match_count - s.matches.length > 1 ? 's' : ''}
              </p>
            {/if}
          {/if}
        </article>
      {/each}
    {/each}
    {#if next}
      <button type="button" class="older" disabled={loading} onclick={() => load(true)}>
        {loading ? 'Chargement…' : 'Plus ancien'}
      </button>
    {/if}
  </div>
{/if}

<style>
  .back {
    display: inline-block;
    margin-bottom: 0.4rem;
  }
  h2 {
    margin: 0 0 0.6rem;
  }
  h3 {
    margin: 0.9rem 0 0.4rem;
    font-size: 0.9rem;
    color: var(--muted);
    font-weight: 600;
  }
  .sr {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip: rect(0 0 0 0);
  }
  .search input {
    width: 100%;
    box-sizing: border-box;
    min-height: 44px;
    font-size: 1rem;
    padding: 0 0.75rem;
    border: 1px solid var(--line);
    border-radius: 10px;
    background: var(--card);
    color: var(--text);
  }
  .filters {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    margin: 0.6rem 0 0.4rem;
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
  }
  .chip {
    min-height: 36px;
    padding: 0 0.8rem;
    border-radius: 999px;
    border: 1px solid var(--line);
    background: var(--card);
    color: var(--text);
    font-size: 0.85rem;
  }
  .chip.on {
    background: var(--series-1);
    border-color: var(--series-1);
    color: #fff;
    font-weight: 600;
  }
  .row {
    display: flex;
    gap: 0.5rem;
    flex-wrap: wrap;
  }
  select {
    min-height: 40px;
    max-width: 12rem;
    border: 1px solid var(--line);
    border-radius: 8px;
    background: var(--card);
    color: var(--text);
    padding: 0 0.4rem;
    font-size: 0.85rem;
  }
  .results {
    transition: opacity 0.15s;
  }
  .dim {
    opacity: 0.55;
  }
  .session {
    margin: 0 0 0.5rem;
    min-width: 0;
  }
  .title {
    font-weight: 600;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
    overflow-wrap: anywhere;
  }
  .meta {
    margin: 0.15rem 0 0;
  }
  .matches {
    list-style: none;
    margin: 0.45rem 0 0;
    padding: 0;
    display: grid;
    gap: 0.35rem;
  }
  .matches li {
    font-size: 0.88rem;
    line-height: 1.35;
    overflow-wrap: anywhere;
  }
  .kind {
    display: inline-block;
    padding: 0 0.4rem;
    margin-right: 0.3rem;
    border-radius: 4px;
    background: var(--muted-bg);
    color: var(--muted-fg);
    font-size: 0.72rem;
  }
  .snippet.mono {
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: 0.8rem;
  }
  mark {
    background: none;
    color: inherit;
    font-weight: 700;
    text-decoration: underline;
    text-decoration-color: var(--series-1);
    text-decoration-thickness: 2px;
    text-underline-offset: 2px;
  }
  .more {
    margin: 0.3rem 0 0;
  }
  .older {
    width: 100%;
    min-height: 44px;
    margin-top: 0.5rem;
  }
  .error {
    color: var(--error-fg);
  }
</style>
