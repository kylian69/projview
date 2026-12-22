<script>
  import HomeFilters from './HomeFilters.svelte';
  import NotificationList from './NotificationList.svelte';
  import ProjectCard from './ProjectCard.svelte';
  import SessionCard from './SessionCard.svelte';
  import { timeAgo } from '../lib/format.js';
  import {
    activeCount,
    defaultFilters,
    homeList,
    isDefault,
    loadFilters,
    saveFilters,
  } from '../lib/home.js';
  import { live } from '../lib/live.svelte.js';
  import { splitProjects } from '../lib/projects.js';
  import { projectHref } from '../lib/router.js';
  import { pinnedSessions, todoSessions } from '../lib/sessions.js';

  /** @type {{ now: number }} */
  let { now } = $props();
  let filters = $state(loadFilters());
  $effect(() => saveFilters($state.snapshot(filters)));

  // Jamais filtré : une action en attente reste visible.
  const todo = $derived(todoSessions(live.sessions, now));
  const pinned = $derived(pinnedSessions(live.sessions));
  // Sans filtre ni tri choisi, ne pas répéter les cartes déjà affichées plus haut.
  const above = $derived(new Set(isDefault(filters) ? [...todo, ...pinned].map((s) => s.id) : []));
  const all = $derived(
    homeList(live.sessions, filters, live.notifications, now).filter((s) => !above.has(s.id)),
  );
  const projects = $derived(splitProjects(live.projects, live.sessions, now));

  const PAGE = 20;
  let limit = $state(PAGE);
  const reset = () => {
    filters = defaultFilters();
    limit = PAGE;
  };
</script>

<section class="todo" class:active={todo.length > 0}>
  {#if todo.length > 0}
    <strong>{todo.length}</strong> session{todo.length > 1 ? 's' : ''} à traiter
  {:else}
    Rien à traiter
  {/if}
</section>
{#if todo.length > 0}
  <div class="list">
    {#each todo as s (s.id)}
      <SessionCard session={s} {now} />
    {/each}
  </div>
{/if}

<NotificationList {now} />

{#if pinned.length > 0}
  <h2>Épinglées</h2>
  <div class="list">
    {#each pinned as s (s.id)}
      <SessionCard session={s} {now} />
    {/each}
  </div>
{/if}

<h2>Toutes les conversations</h2>
{#if !live.loaded}
  <p class="muted">Chargement…</p>
{:else if live.sessions.length === 0}
  <p class="card muted">
    Aucune session en cours. Lance <code>claude</code> sur une machine équipée de
    <code>projview install</code> : elle apparaîtra ici.
  </p>
{:else}
  <HomeFilters bind:filters sessions={live.sessions} onreset={reset} />
  {#if all.length === 0 && !isDefault(filters)}
    <p class="card muted">
      Aucune conversation ne correspond {activeCount(filters) > 1 ? 'aux filtres' : 'au filtre'}.
    </p>
  {/if}
  <div class="list">
    {#each all.slice(0, limit) as s (s.id)}
      <SessionCard session={s} {now} />
    {/each}
  </div>
  {#if all.length > limit}
    <button type="button" class="more" onclick={() => (limit += PAGE)}>
      Afficher plus ({all.length - limit})
    </button>
  {/if}
  <p class="muted small">
    {above.size > 0
      ? `${above.size} autre${above.size > 1 ? 's' : ''} déjà affichée${above.size > 1 ? 's' : ''} plus haut. `
      : ''}Sessions ouvertes, et fermées depuis moins de 24 h. Le reste est dans
    <a href="#/history">l’historique</a>.
  </p>
{/if}

<h2>Projets</h2>
{#if !live.projectsLoaded}
  <p class="muted">Chargement…</p>
{:else if projects.registered.length === 0}
  <p class="card muted">
    Aucun projet enregistré. Lance <code>projview</code> dans le dossier d'un projet pour créer sa page.
  </p>
{/if}
<div class="list">
  {#each projects.registered as p (p.id)}
    <ProjectCard project={p} {now} />
  {/each}
</div>

{#if projects.others.length > 0}
  <details>
    <summary>Autres dépôts vus par les hooks ({projects.others.length})</summary>
    <p class="muted small">
      Dépôts où une session a tourné, sans <code>projview</code> lancé : leur page existe, avec moins
      de détails.
    </p>
    <ul class="others card">
      {#each projects.others as p (p.id)}
        <li>
          <a href={projectHref(p.id)}>{p.name}</a>
          <span class="muted small">
            {p.active > 0 ? `${p.active} en cours · ` : ''}{timeAgo(p.last_activity_at, now)}
          </span>
        </li>
      {/each}
    </ul>
  </details>
{/if}

<style>
  .todo {
    padding: 0.8rem 1rem;
    border-radius: 12px;
    background: var(--muted-bg);
    color: var(--muted-fg);
    font-size: 1.05rem;
    margin-bottom: 1rem;
  }
  .todo.active {
    background: var(--waiting-bg);
    color: var(--waiting-fg);
    box-shadow: inset 0 0 0 2px var(--waiting-strong);
    font-size: 1.2rem;
  }
  h2 {
    font-size: 1rem;
    margin: 1.4rem 0 0.6rem;
  }
  .list {
    display: grid;
    gap: 0.75rem;
  }
  .more {
    width: 100%;
    min-height: 44px;
    margin-top: 0.75rem;
  }
  details {
    margin-top: 1.5rem;
  }
  summary {
    cursor: pointer;
    color: var(--muted);
    margin-bottom: 0.75rem;
  }
  .others {
    list-style: none;
    margin: 0;
    padding: 0.3rem 1rem;
  }
  .others li {
    display: flex;
    justify-content: space-between;
    gap: 0.6rem;
    padding: 0.45rem 0;
    border-bottom: 1px solid var(--line);
    overflow-wrap: anywhere;
  }
  .others li:last-child {
    border-bottom: 0;
  }
  .others span {
    white-space: nowrap;
  }
</style>
