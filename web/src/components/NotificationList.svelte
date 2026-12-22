<script>
  // Notifications récentes non lues, une par conversation (phase 12).
  import { agentLabel } from '../lib/agents.js';
  import { folderName, timeAgo } from '../lib/format.js';
  import { live, readAllNotifications } from '../lib/live.svelte.js';
  import { noteLabel, unreadList } from '../lib/notifications.js';
  import { sessionHref } from '../lib/router.js';

  /** @type {{ now: number }} */
  let { now } = $props();
  const unread = $derived(unreadList(live.notifications));
  let showAll = $state(false);
  const FIRST = 5;
  const shown = $derived(showAll ? unread : unread.slice(0, FIRST));
</script>

<div class="head">
  <h2>
    Notifications récentes
    {#if unread.length > 0}
      <span class="count" aria-label="{unread.length} conversations non lues">{unread.length}</span>
    {/if}
  </h2>
  {#if unread.length > 0}
    <button type="button" class="small" onclick={() => readAllNotifications(unread[0].created_at)}>
      Tout marquer comme lu
    </button>
  {/if}
</div>

{#if unread.length === 0}
  <p class="muted small">
    {live.notificationsLoaded ? 'Aucune notification non lue.' : 'Chargement…'}
  </p>
{:else}
  <ul class="card">
    {#each shown as n (n.session_id)}
      <li>
        <a href={sessionHref(n.session_id)}>
          <span class="unread-dot" role="img" aria-label="Non lue"></span>
          <span class="what">
            <strong>{n.project_name || folderName(n.cwd)}</strong>
            <span class="small">{noteLabel(n.kind)}</span>
            <span class="muted small title">
              {agentLabel(n.agent)}{n.title ? ` · ${n.title}` : ''}
            </span>
          </span>
          <span class="muted small when">{timeAgo(n.created_at, now)}</span>
        </a>
      </li>
    {/each}
  </ul>
  {#if unread.length > FIRST}
    <button type="button" class="small" onclick={() => (showAll = !showAll)}>
      {showAll ? 'Moins' : `Les ${unread.length} notifications`}
    </button>
  {/if}
{/if}

<style>
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0 0.8rem;
    margin: 1.4rem 0 0.4rem;
  }
  h2 {
    font-size: 1rem;
    margin: 0;
  }
  .count {
    display: inline-block;
    min-width: 1.5em;
    padding: 0 0.4em;
    border-radius: 999px;
    background: var(--link);
    color: var(--card);
    text-align: center;
  }
  button {
    min-height: 44px;
    padding: 0 0.8rem;
    border: 1px solid var(--line);
    border-radius: 10px;
    background: var(--card);
    color: var(--text);
  }
  ul {
    list-style: none;
    margin: 0 0 0.5rem;
    padding: 0 1rem;
  }
  li + li {
    border-top: 1px solid var(--line);
  }
  li a {
    display: flex;
    align-items: center;
    gap: 0.7rem;
    min-height: 44px;
    padding: 0.55rem 0;
    color: inherit;
    text-decoration: none;
  }
  .what {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 0 0.6rem;
    overflow-wrap: anywhere;
  }
  .title {
    flex-basis: 100%;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .when {
    white-space: nowrap;
  }
  p {
    margin: 0;
  }
</style>
