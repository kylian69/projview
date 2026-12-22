<script>
  // Fichiers modifiés et commits d'une session (phase 10, F2 et F4).
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { clock } from '../lib/format.js';
  import { onLiveEvent } from '../lib/live.svelte.js';
  import { isCodex } from '../lib/permissions.js';
  import { formatCost } from '../lib/usage.js';
  import { costPerCommit, shortHash } from '../lib/work.js';

  /** @type {{ id: string, session: any }} */
  let { id, session } = $props();

  /** @type {any[]} */
  let files = $state([]);
  /** @type {any[]} */
  let commits = $state([]);
  let loaded = $state(false);
  let showAll = $state(false);
  const FIRST = 15;

  const perCommit = $derived(costPerCommit(session, commits.length));
  const shown = $derived(showAll ? files : files.slice(0, FIRST));

  async function load() {
    try {
      const base = `/api/sessions/${encodeURIComponent(id)}`;
      const [f, c] = await Promise.all([api(`${base}/files`), api(`${base}/commits`)]);
      files = f.files;
      commits = c.commits;
    } catch {
      // encart vide : la page reste utilisable
    } finally {
      loaded = true;
    }
  }

  /** @type {ReturnType<typeof setTimeout> | undefined} */
  let timer;
  onMount(() => {
    load();
    // Fichiers après chaque modification ; commits après une fin de tour
    // (l'instantané du dépôt suit le Stop).
    const off = onLiveEvent((e) => {
      if (e.session_id !== id) return;
      if (e.type === 'Stop' || e.type === 'PostToolUse' || e.type === 'SessionEnd') {
        clearTimeout(timer);
        timer = setTimeout(load, e.type === 'PostToolUse' ? 1500 : 4000);
      }
    });
    return () => {
      off();
      clearTimeout(timer);
    };
  });
</script>

<section class="card">
  <h3>Commits de la session <span class="muted small">{commits.length || ''}</span></h3>
  {#if commits.length > 0}
    {#if perCommit != null}
      <p class="muted small">≈ {formatCost(perCommit)} par commit (coût de la session réparti)</p>
    {/if}
    <ul class="list">
      {#each commits as c (c.hash)}
        <li>
          {#if c.url}
            <a class="mono" href={c.url} target="_blank" rel="noopener noreferrer">
              {shortHash(c.hash)}
            </a>
          {:else}
            <span class="mono">{shortHash(c.hash)}</span>
          {/if}
          <span class="subject">{c.subject}</span>
          <span class="muted small">{clock(c.ts)}</span>
        </li>
      {/each}
    </ul>
  {:else if loaded}
    <p class="muted small">
      Aucun commit rattaché. Un commit apparaît ici après l'instantané du dépôt qui suit la fin du
      tour.
    </p>
  {/if}

  <h3>Fichiers touchés <span class="muted small">{files.length || ''}</span></h3>
  {#if files.length > 0}
    <ul class="list">
      {#each shown as f (f.path)}
        <li>
          {#if f.url}
            <a class="mono path" href={f.url} target="_blank" rel="noopener noreferrer">{f.path}</a>
          {:else}
            <span class="mono path">{f.path}</span>
          {/if}
          <span class="muted small">
            {f.count > 1 ? `${f.count} modif.` : ''}
            {clock(f.last_at)}
          </span>
        </li>
      {/each}
    </ul>
    {#if files.length > FIRST}
      <button type="button" class="more" onclick={() => (showAll = !showAll)}>
        {showAll ? 'Moins' : `Les ${files.length} fichiers`}
      </button>
    {/if}
  {:else if loaded}
    <p class="muted small">
      Aucun fichier modifié{isCodex(id) ? ' par un patch' : ''}.
    </p>
  {/if}
  {#if isCodex(id) && loaded}
    <p class="muted small">
      Les fichiers modifiés par une commande shell de Codex n’y figurent pas : voir les commits.
    </p>
  {/if}
</section>

<style>
  section {
    display: grid;
    gap: 0.5rem;
  }
  h3,
  p {
    margin: 0;
  }
  .list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    gap: 0.35rem;
  }
  .list li {
    display: flex;
    flex-wrap: wrap;
    gap: 0.2rem 0.6rem;
    align-items: baseline;
  }
  .path,
  .subject {
    overflow-wrap: anywhere;
  }
  .subject {
    flex: 1 1 12rem;
  }
  .more {
    justify-self: start;
    min-height: 44px;
    font: inherit;
  }
</style>
