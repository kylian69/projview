<script>
  import { isCodex } from '../lib/permissions.js';
  import PauseBox from './PauseBox.svelte';
  import PermissionBox from './PermissionBox.svelte';
  import PinButton from './PinButton.svelte';
  import StateBadge from './StateBadge.svelte';
  import ContextGauge from './ContextGauge.svelte';
  import { effectiveState, modelName, placeName, reasonLabel, timeAgo } from '../lib/format.js';
  import { live } from '../lib/live.svelte.js';
  import { isUnread } from '../lib/notifications.js';
  import { sessionHref } from '../lib/router.js';

  /** @type {{ session: any, now: number }} */
  let { session, now } = $props();
  const unread = $derived(isUnread(live.notifications[session.id]));
  const state = $derived(effectiveState(session, now));
  const task = $derived(session.current_task || session.title || session.last_prompt);
  // Branche d'un worktree, sinon nom du dossier (phase 10, F5).
  const folder = $derived(placeName(session));
  // Le nom du projet d'abord ; le dossier seulement s'il apporte quelque chose.
  const name = $derived(session.project_name || folder);
</script>

<div class="wrap">
  <a
    class="card session tone-{state}"
    class:pinned={!!session.pinned_at}
    class:unread
    href={sessionHref(session.id)}
  >
    <div class="top">
      <StateBadge {state} />
      <span class="muted small">{timeAgo(session.last_event_at, now)}</span>
    </div>
    <div class="title">
      {#if unread}<span class="unread-dot" role="img" aria-label="Non lue"></span>{/if}
      <strong>{name}</strong>
      {#if isCodex(session.id)}<span class="small mono">Codex</span>{/if}
      <span class="muted small">
        {name !== folder || session.worktree ? folder + ' · ' : ''}{session.machine}{session.model
          ? ' · ' + modelName(session.model)
          : ''}
      </span>
    </div>
    {#if state === 'waiting'}
      <p class="waiting">
        {reasonLabel(session.waiting_reason)}{#if session.waiting_detail}&nbsp;: <code>
            {session.waiting_detail}
          </code>{/if}
      </p>
    {:else if state === 'error' && session.error_detail}
      <p class="err">{session.error_detail}</p>
    {/if}
    {#if task}<p class="task">{task}</p>{/if}
    <ContextGauge {session} />
    {#if session.last_tool && state !== 'closed'}
      <p class="muted small last">
        <span class="mono">{session.last_tool}</span>{session.last_summary
          ? ' — ' + session.last_summary
          : ''}
      </p>
    {/if}
  </a>
  <span class="pin-slot"><PinButton {session} /></span>
  {#if state === 'limited'}<div class="pause-slot"><PauseBox {session} {now} /></div>{/if}
  {#if state === 'waiting'}<div class="pause-slot"><PermissionBox {session} {now} /></div>{/if}
</div>

<style>
  .wrap {
    position: relative;
  }
  .pin-slot {
    position: absolute;
    top: 0.25rem;
    right: 0.35rem;
  }
  .session {
    display: grid;
    gap: 0.35rem;
    color: inherit;
    text-decoration: none;
  }
  .session.tone-waiting {
    border-color: var(--waiting-strong);
    border-width: 2px;
  }
  .session.unread {
    box-shadow: inset 3px 0 0 var(--link);
  }
  .pause-slot {
    margin-top: 0.35rem;
  }
  .session.tone-limited {
    border-color: var(--paused-fg);
  }
  .session.tone-error {
    border-color: var(--error-fg);
  }
  .top {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 0.5rem;
    padding-right: 2.2rem; /* place de l'épingle */
  }
  .title {
    display: flex;
    flex-wrap: wrap;
    gap: 0.2rem 0.6rem;
    align-items: baseline;
    font-size: 1.1rem;
  }
  p {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .task {
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }
  .last {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .waiting {
    color: var(--waiting-fg);
    font-weight: 600;
  }
  .err {
    color: var(--error-fg);
  }
</style>
