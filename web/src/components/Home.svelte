<script>
  import ProjectCard from './ProjectCard.svelte';
  import SessionCard from './SessionCard.svelte';
  import { timeAgo } from '../lib/format.js';
  import { live } from '../lib/live.svelte.js';
  import { splitProjects } from '../lib/projects.js';
  import { projectHref } from '../lib/router.js';
  import { splitSessions, todoCount } from '../lib/sessions.js';

  /** @type {{ now: number }} */
  let { now } = $props();
  const groups = $derived(splitSessions(live.sessions, now));
  const todo = $derived(todoCount(live.sessions, now));
  const projects = $derived(splitProjects(live.projects, live.sessions, now));
</script>

<section class="todo" class:active={todo > 0}>
  {#if todo > 0}
    <strong>{todo}</strong> session{todo > 1 ? 's' : ''} à traiter
  {:else}
    Rien à traiter
  {/if}
</section>

{#if groups.pinned.length > 0}
  <h2>Épinglées</h2>
  <div class="list">
    {#each groups.pinned as s (s.id)}
      <SessionCard session={s} {now} />
    {/each}
  </div>
{/if}

<h2>Sessions en cours</h2>
{#if !live.loaded}
  <p class="muted">Chargement…</p>
{:else if groups.open.length === 0 && groups.pinned.some((s) => s.state !== 'closed')}
  <p class="muted small">Les sessions en cours sont toutes épinglées, ci-dessus.</p>
{:else if groups.open.length === 0}
  <p class="card muted">
    Aucune session en cours. Lance <code>claude</code> sur une machine équipée de
    <code>projview install</code> : elle apparaîtra ici.
  </p>
{/if}

<div class="list">
  {#each groups.open as s (s.id)}
    <SessionCard session={s} {now} />
  {/each}
</div>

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

{#if groups.closed.length > 0}
  <details>
    <summary>Sessions fermées ces dernières 24 h ({groups.closed.length})</summary>
    <div class="list">
      {#each groups.closed as s (s.id)}
        <SessionCard session={s} {now} />
      {/each}
    </div>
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
