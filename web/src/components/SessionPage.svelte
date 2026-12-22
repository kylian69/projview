<script>
  import { isCodex } from '../lib/permissions.js';
  import PauseBox from './PauseBox.svelte';
  import PermissionBox from './PermissionBox.svelte';
  import PinButton from './PinButton.svelte';
  import SessionWork from './SessionWork.svelte';
  import { onMount } from 'svelte';
  import StateBadge from './StateBadge.svelte';
  import ContextGauge from './ContextGauge.svelte';
  import UsageChart from './UsageChart.svelte';
  import { api } from '../lib/api.js';
  import { externalLink, isStandalone } from '../lib/external.js';
  import {
    clock,
    effectiveState,
    eventLabel,
    eventTone,
    placeName,
    modelName,
    reasonLabel,
    shortId,
    timeAgo,
  } from '../lib/format.js';
  import { live, markRead, onLiveEvent } from '../lib/live.svelte.js';
  import { seen } from '../lib/notifications.js';
  import { projectHref } from '../lib/router.js';
  import { feedRows, mergeEvents, oldestId, toolDuration, touchesTasks } from '../lib/sessions.js';
  import {
    tokenTotal,
    formatCost,
    formatPct,
    formatTokens,
    resetLabel,
    statusOf,
  } from '../lib/usage.js';

  /** @type {{ id: string, now: number }} */
  let { id, now } = $props();

  /** @type {any} */
  let detail = $state(null);
  /** @type {any[]} */
  let tasks = $state([]);
  /** @type {any[]} */
  let feed = $state([]);
  let essential = $state(false);
  const rows = $derived(feedRows(feed, essential));
  let error = $state('');
  let more = $state(true);
  let loadingMore = $state(false);
  const PAGE = 100;

  // La version la plus récente de la session : celle du flux si elle existe.
  const session = $derived(live.sessions.find((s) => s.id === id) ?? detail);
  const state = $derived(session ? effectiveState(session, now) : 'unknown');
  const status = $derived(statusOf(session));
  const external = $derived(session ? externalLink(session, isStandalone()) : null);

  async function loadDetail() {
    try {
      const r = await api(`/api/sessions/${encodeURIComponent(id)}`);
      detail = r.session;
      tasks = r.tasks;
      error = '';
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    }
  }

  async function loadFeed() {
    const r = await api(`/api/sessions/${encodeURIComponent(id)}/events?limit=${PAGE}`);
    feed = mergeEvents(feed, r.events);
    if (r.events.length < PAGE) more = false;
  }

  async function loadOlder() {
    loadingMore = true;
    try {
      const r = await api(
        `/api/sessions/${encodeURIComponent(id)}/events?limit=${PAGE}&before=${oldestId(feed)}`,
      );
      feed = mergeEvents(feed, r.events);
      if (r.events.length < PAGE) more = false;
    } finally {
      loadingMore = false;
    }
  }

  // Notification de cette conversation : lue à l'ouverture de la page, au
  // retour au premier plan ou au premier geste, pas si la page reste ouverte
  // sans personne devant.
  let attention = $state(0);
  $effect(() => {
    void id;
    const look = () => {
      if (document.visibilityState === 'visible') attention = Date.now();
    };
    look();
    const events = ['focus', 'pointerdown', 'keydown'];
    document.addEventListener('visibilitychange', look);
    for (const e of events) window.addEventListener(e, look);
    return () => {
      document.removeEventListener('visibilitychange', look);
      for (const e of events) window.removeEventListener(e, look);
    };
  });
  $effect(() => {
    const n = live.notifications[id];
    if (seen(n, attention, Date.now())) markRead(n);
  });

  /** @type {ReturnType<typeof setTimeout> | undefined} */
  let taskTimer;
  onMount(() => {
    loadDetail();
    loadFeed().catch(() => {});
    const off = onLiveEvent((e) => {
      if (e.type === 'resync') {
        loadDetail();
        loadFeed().catch(() => {});
        return;
      }
      if (e.session_id !== id) return;
      feed = mergeEvents(feed, [e]);
      if (touchesTasks(e)) {
        clearTimeout(taskTimer);
        taskTimer = setTimeout(loadDetail, 300);
      }
    });
    return () => {
      off();
      clearTimeout(taskTimer);
    };
  });

  /** @param {string} s */
  const taskIcon = (s) => (s === 'completed' ? '✓' : s === 'in_progress' ? '▶' : '○');
</script>

<nav class="crumbs">
  <a class="back" href="#/">← Accueil</a>
  {#if session?.project_id}
    <a class="back" href={projectHref(session.project_id)}>
      Projet {session.project_name || ''}
    </a>
  {/if}
</nav>

{#if error && !session}
  <p class="card">Session introuvable ({error}).</p>
{:else if !session}
  <p class="muted">Chargement…</p>
{:else}
  <header class="card head tone-{state}">
    <span class="pin-slot"><PinButton {session} onchange={(s) => (detail = s)} /></span>
    <div class="title">
      <h2>{session.title || placeName(session)}</h2>
      <span class="muted small mono">
        {isCodex(session.id) ? 'Codex · ' : ''}{shortId(session.id.replace(/^codex-/, ''))}
      </span>
    </div>
    <div class="status">
      <StateBadge {state} large />
      {#if external}
        <a class="external" href={external.href} target="_blank" rel="noopener noreferrer">
          {external.label} <span aria-hidden="true">↗</span>
        </a>
      {/if}
    </div>
    {#if state === 'waiting'}
      <div class="waiting">
        <strong>{reasonLabel(session.waiting_reason)}</strong>
        {#if session.waiting_detail}<code>{session.waiting_detail}</code>{/if}
        <span class="small">
          depuis {timeAgo(session.waiting_since, now).replace('il y a ', '')}
        </span>
      </div>
      <PermissionBox {session} {now} />
    {:else if state === 'error' && session.error_detail}
      <p class="err">{session.error_detail}</p>
    {:else if state === 'limited'}
      <PauseBox {session} {now} onchange={(s) => (detail = s)} />
    {/if}
    <dl class="small">
      <dt>Machine</dt>
      <dd>{session.machine || '—'}</dd>
      <dt>Modèle</dt>
      <dd>
        {modelName(session.model) || '—'}{session.claude_code_version
          ? ` · Claude Code ${session.claude_code_version}`
          : ''}
      </dd>
      <dt>Mode</dt>
      <dd>{session.permission_mode || '—'}</dd>
      <dt>Début</dt>
      <dd>{timeAgo(session.started_at, now)}</dd>
      <dt>Activité</dt>
      <dd>{timeAgo(session.last_event_at, now)} · {session.event_count} événements</dd>
      <dt>Dossier</dt>
      <dd class="mono">{session.cwd}</dd>
      {#if session.branch}
        <dt>Branche</dt>
        <dd class="mono">{session.branch}{session.worktree ? ' (worktree)' : ''}</dd>
      {/if}
    </dl>
  </header>

  <section class="card">
    <h3>Contexte et consommation</h3>
    <ContextGauge {session} large />
    {#if session.messages > 0}
      <dl class="small totals">
        {#if isCodex(session.id)}
          <dt>Total des tokens</dt>
          <dd>{tokenTotal(session).toLocaleString('fr-FR')}</dd>
        {/if}
        <dt>Entrée hors cache</dt>
        <dd>{formatTokens(session.tokens_in)}</dd>
        <dt>Cache lu</dt>
        <dd>{formatTokens(session.cache_read)}</dd>
        <dt>Cache écrit</dt>
        <dd>{formatTokens(session.cache_write)}</dd>
        <dt>Sortie</dt>
        <dd>{formatTokens(session.tokens_out)}</dd>
        <dt>Messages</dt>
        <dd>
          {session.messages}{#if !isCodex(session.id)}
            · {session.tool_calls} appels d'outils{/if}
        </dd>
        <dt>Coût</dt>
        <dd>
          {#if session.cost_unknown === session.messages}Tarif non renseigné{:else}{formatCost(
              session.cost_usd,
            )}
            <span class="muted">équivalent API</span>{#if session.cost_unknown}
              <span class="muted"> · {session.cost_unknown} messages sans tarif</span>{/if}{/if}
        </dd>
        {#if status?.cost_usd != null}
          <dt>Barre d'état</dt>
          <dd>
            {formatCost(status.cost_usd)}{status.used_percentage != null
              ? ` · contexte ${formatPct(status.used_percentage)}`
              : ''}
            <span class="muted">({clock(status.at)})</span>
          </dd>
        {/if}
        {#if status?.five_hour}
          <dt>Quota 5 h</dt>
          <dd>
            {formatPct(status.five_hour.used_percentage)}
            <span class="muted">
              · remis à zéro à {resetLabel(status.five_hour.resets_at, now)}
            </span>
          </dd>
        {/if}
        {#if status?.seven_day}
          <dt>Quota 7 j</dt>
          <dd>
            {formatPct(status.seven_day.used_percentage)}
            <span class="muted">· remis à zéro {resetLabel(status.seven_day.resets_at, now)}</span>
          </dd>
        {/if}
      </dl>
    {/if}
    <UsageChart {id} {session} />
  </section>

  <section class="card">
    <h3>Tâche en cours</h3>
    <p>{session.current_task || session.last_prompt || '—'}</p>
    {#if tasks.length > 0}
      <h3>Tâches de l'agent</h3>
      <ul class="tasks">
        {#each tasks as t (t.id)}
          <li class="task-{t.state}">
            <span class="icon">{taskIcon(t.state)}</span>
            {t.state === 'in_progress' && t.active_form ? t.active_form : t.title}
          </li>
        {/each}
      </ul>
    {/if}
  </section>

  <SessionWork {id} {session} />

  <section class="card">
    <h3>
      Événements
      <span
        class="dot"
        class:on={live.connected}
        title={live.connected ? 'en direct' : 'hors ligne'}
      ></span>
    </h3>
    <label class="filter small">
      <input type="checkbox" bind:checked={essential} />
      Prompts, erreurs et attentes seulement
    </label>
    <ol class="feed">
      {#each rows as r (r.key)}
        {@const e = r.e}
        <li class="ev tone-{r.status === 'fail' ? 'error' : eventTone(e.type)}">
          <span class="time mono small">{clock(e.ts)}</span>
          <span class="what">
            {#if r.status}
              <span
                class="res {r.status}"
                title={r.status === 'ok' ? 'réussi' : r.status === 'fail' ? 'en échec' : 'en cours'}
              ></span>
            {/if}
            <strong>{r.status ? 'Outil' : eventLabel(e.type)}</strong>{#if e.tool}&nbsp;<span
                class="mono"
              >
                {e.tool}
              </span>{/if}
            {#if r.ms !== undefined}<span class="muted small">{toolDuration(r.ms)}</span>{/if}
            {#if e.summary}<span class="summary">{e.summary}</span>{/if}
          </span>
        </li>
      {/each}
    </ol>
    {#if essential && rows.length === 0 && feed.length > 0}
      <p class="muted small">Rien de cet ordre parmi les événements chargés.</p>
    {/if}
    {#if more && feed.length > 0}
      <button class="more" onclick={loadOlder} disabled={loadingMore}>Plus anciens</button>
    {/if}
  </section>
{/if}

<style>
  .crumbs {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem 1.2rem;
    margin-bottom: 0.75rem;
  }
  .back {
    display: inline-block;
    text-decoration: none;
  }
  section,
  header {
    margin-bottom: 0.75rem;
  }
  .head {
    display: grid;
    gap: 0.6rem;
    justify-items: start;
    position: relative;
  }
  .pin-slot {
    position: absolute;
    top: 0.3rem;
    right: 0.35rem;
  }
  .head.tone-limited {
    border: 2px solid var(--paused-fg);
  }
  .head.tone-waiting {
    border: 2px solid var(--waiting-strong);
  }
  .title {
    display: flex;
    gap: 0.6rem;
    align-items: baseline;
    flex-wrap: wrap;
    padding-right: 2.4rem; /* place de l'épingle */
  }
  .status {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.6rem;
  }
  .external {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    min-height: 44px;
    padding: 0 0.9rem;
    border: 1px solid var(--line);
    border-radius: 8px;
    background: var(--bg);
    color: var(--text);
    font-weight: 600;
    text-decoration: none;
  }
  h2,
  h3 {
    margin: 0;
  }
  h3 {
    font-size: 0.95rem;
    color: var(--muted);
    margin-bottom: 0.4rem;
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  h3:not(:first-child) {
    margin-top: 0.9rem;
  }
  p {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .waiting {
    display: grid;
    gap: 0.3rem;
    padding: 0.6rem 0.8rem;
    border-radius: 8px;
    background: var(--waiting-bg);
    color: var(--waiting-fg);
    width: 100%;
    overflow-wrap: anywhere;
  }
  .err {
    color: var(--error-fg);
  }
  dl {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: 0.15rem 0.8rem;
    margin: 0;
  }
  dt {
    color: var(--muted);
  }
  .totals {
    margin-top: 0.6rem;
    font-variant-numeric: tabular-nums;
  }
  dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .tasks {
    list-style: none;
    padding: 0;
    margin: 0;
    display: grid;
    gap: 0.25rem;
  }
  .icon {
    display: inline-block;
    width: 1.3rem;
  }
  .task-completed {
    color: var(--muted);
    text-decoration: line-through;
  }
  .task-in_progress {
    font-weight: 650;
    color: var(--working-fg);
  }
  .filter {
    display: flex;
    gap: 0.45rem;
    align-items: center;
    min-height: 36px;
    margin: -0.2rem 0 0.3rem;
  }
  .res {
    display: inline-block;
    width: 0.55rem;
    height: 0.55rem;
    border-radius: 50%;
    margin-right: 0.3rem;
    vertical-align: 0.05rem;
    background: var(--muted);
  }
  .res.ok {
    background: var(--idle-fg);
  }
  .res.fail {
    background: var(--error-fg);
  }
  .res.running {
    background: transparent;
    border: 2px solid var(--working-fg);
  }
  .feed {
    list-style: none;
    padding: 0;
    margin: 0;
  }
  .ev {
    display: grid;
    grid-template-columns: 4.6rem 1fr;
    gap: 0.5rem;
    padding: 0.35rem 0 0.35rem 0.5rem;
    border-top: 1px solid var(--line);
    border-left: 3px solid transparent;
  }
  .ev.tone-waiting {
    border-left-color: var(--waiting-strong);
  }
  .ev.tone-error {
    border-left-color: var(--error-fg);
  }
  .ev.tone-idle {
    border-left-color: var(--idle-fg);
  }
  .ev.tone-working {
    border-left-color: var(--working-fg);
  }
  .time {
    color: var(--muted);
    padding-top: 0.1rem;
  }
  .what {
    overflow-wrap: anywhere;
  }
  .summary {
    display: block;
    color: var(--muted);
    font-size: 0.9rem;
  }
  .dot {
    width: 0.55rem;
    height: 0.55rem;
    border-radius: 50%;
    background: var(--muted-bg);
    display: inline-block;
  }
  .dot.on {
    background: #22c55e;
  }
  .more {
    margin-top: 0.6rem;
    width: 100%;
    padding: 0.55rem;
    border-radius: 8px;
    border: 1px solid var(--line);
    background: var(--bg);
    color: var(--text);
  }
</style>
