<script>
  import { timeAgo } from '../lib/format.js';
  import { progressPct, stackOf } from '../lib/projects.js';
  import { projectHref } from '../lib/router.js';

  /** @type {{ project: any, now: number }} */
  let { project, now } = $props();
  const stack = $derived(stackOf(project.stack).slice(0, 5));
  const pct = $derived(progressPct(project.checked, project.total));
</script>

<a class="card project" href={projectHref(project.id)}>
  <div class="top">
    <strong class="name">{project.name}</strong>
    {#if project.active > 0}
      <span class="active small">
        {project.active} session{project.active > 1 ? 's' : ''} en cours
      </span>
    {/if}
  </div>
  {#if stack.length}
    <ul class="chips">
      {#each stack as s (s)}<li>{s}</li>{/each}
    </ul>
  {/if}
  {#if pct !== null}
    <div class="progress">
      <div class="bar" role="presentation"><span style:width="{pct}%"></span></div>
      <span class="small">{project.checked}/{project.total} cases · {pct} %</span>
    </div>
  {/if}
  <p class="muted small meta">
    {#if project.branch}<span class="mono">{project.branch}</span>&nbsp;·&nbsp;{/if}{timeAgo(
      project.last_activity_at,
      now,
    ) || 'pas encore d’activité'}{#if project.todo_count}&nbsp;· {project.todo_count} TODO{/if}
  </p>
</a>

<style>
  .project {
    display: grid;
    gap: 0.45rem;
    color: inherit;
    text-decoration: none;
  }
  .top {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    gap: 0.5rem;
  }
  .name {
    font-size: 1.1rem;
    overflow-wrap: anywhere;
  }
  .active {
    color: var(--working-fg);
    background: var(--working-bg);
    border-radius: 999px;
    padding: 0.05rem 0.55rem;
    white-space: nowrap;
  }
  .progress {
    display: grid;
    grid-template-columns: 1fr auto;
    align-items: center;
    gap: 0.6rem;
  }
  .meta {
    margin: 0;
  }
</style>
