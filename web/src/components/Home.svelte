<script>
  import SessionCard from './SessionCard.svelte';
  import { live } from '../lib/live.svelte.js';
  import { splitSessions, todoCount } from '../lib/sessions.js';

  /** @type {{ now: number }} */
  let { now } = $props();
  const groups = $derived(splitSessions(live.sessions, now));
  const todo = $derived(todoCount(live.sessions, now));
</script>

<section class="todo" class:active={todo > 0}>
  {#if todo > 0}
    <strong>{todo}</strong> session{todo > 1 ? 's' : ''} à traiter
  {:else}
    Rien à traiter
  {/if}
</section>

{#if !live.loaded}
  <p class="muted">Chargement…</p>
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

{#if groups.closed.length > 0}
  <details>
    <summary>Fermées ces dernières 24 h ({groups.closed.length})</summary>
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
</style>
