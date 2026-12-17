<script>
  import { onMount } from 'svelte';
  import AnalysisCard from './AnalysisCard.svelte';
  import ProgressCurve from './ProgressCurve.svelte';
  import ProjectTimeline from './ProjectTimeline.svelte';
  import RepoMap from './RepoMap.svelte';
  import SessionCard from './SessionCard.svelte';
  import { api, AuthError, setRemotePermissions } from '../lib/api.js';
  import { timeAgo } from '../lib/format.js';
  import { live, notify, onLiveEvent } from '../lib/live.svelte.js';
  import {
    activeSessionsOf,
    groupSections,
    languageShares,
    progressCurve,
    progressPct,
    stackOf,
  } from '../lib/projects.js';
  import { formatCost } from '../lib/usage.js';
  import { statsHref } from '../lib/router.js';
  import { formatDuration, statsQuery } from '../lib/stats.js';
  import { historyHref } from '../lib/history.js';

  /** @type {{ id: number, now: number }} */
  let { id, now } = $props();

  /** @type {any} */
  let project = $state(null);
  /** @type {any} */
  let timeline = $state(null);
  /** @type {any} */
  let month = $state(null);
  /** @type {any[]} */
  let past = $state([]);
  /** @type {any[]} */
  let analyses = $state([]);
  let error = $state('');
  let more = $state(true);
  let loadingMore = $state(false);
  let rootIndex = $state(0);
  const PAGE = 20;

  const roots = $derived(project?.roots ?? []);
  const root = $derived(roots[Math.min(rootIndex, Math.max(0, roots.length - 1))]);
  const snap = $derived(root?.snapshot ?? null);
  const stack = $derived(stackOf(project?.stack));
  const langs = $derived(languageShares(snap?.languages));
  const files = $derived(groupSections(snap?.sections));
  const pct = $derived(progressPct(snap?.checked ?? 0, snap?.total ?? 0));
  const curve = $derived(progressCurve(timeline?.progress, root));
  const active = $derived(activeSessionsOf(live.sessions, id, now));
  const activeIds = $derived(new Set(active.map((s) => s.id)));
  const pastShown = $derived(
    past
      .filter((s) => !activeIds.has(s.id))
      .map((s) => live.sessions.find((x) => x.id === s.id) ?? s),
  );
  const totalCost = $derived((timeline?.sessions ?? []).reduce((n, s) => n + (s.cost_usd || 0), 0));

  let permBusy = $state(false);

  /** Active ou coupe la réponse aux autorisations depuis projview (D36). */
  async function togglePermissions() {
    if (!project || permBusy) return;
    const on = !project.remote_permissions;
    if (
      on &&
      !confirm(
        "Toute personne qui ouvre projview pourra autoriser les commandes de Claude pour ce projet. L'activer ?",
      )
    )
      return;
    permBusy = true;
    try {
      await setRemotePermissions(project.id, on);
      project = { ...project, remote_permissions: on };
    } catch (e) {
      if (e instanceof AuthError) live.auth = 'needed';
      else notify(`Réglage impossible : ${e instanceof Error ? e.message : String(e)}`);
    }
    permBusy = false;
  }

  async function loadProject() {
    try {
      const [p, t, a] = await Promise.all([
        api(`/api/projects/${id}`),
        api(`/api/projects/${id}/timeline`),
        api(`/api/projects/${id}/analyses`).catch(() => ({ analyses: [] })),
      ]);
      api(
        `/api/stats?${statsQuery({ period: '30j', project: String(id), machine: '' }, new Date())}`,
      )
        .then((r) => (month = r.totals))
        .catch(() => {});
      project = p.project;
      timeline = t;
      analyses = a.analyses;
      error = '';
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    }
  }

  async function loadSessions() {
    const r = await api(`/api/projects/${id}/sessions?limit=${PAGE}`);
    past = r.sessions;
    more = r.sessions.length === PAGE;
  }

  async function loadOlder() {
    loadingMore = true;
    try {
      const last = past[past.length - 1];
      const r = await api(
        `/api/projects/${id}/sessions?limit=${PAGE}&before=${encodeURIComponent(last.started_at)}`,
      );
      const seen = new Set(past.map((s) => s.id));
      past = past.concat(r.sessions.filter((/** @type {any} */ s) => !seen.has(s.id)));
      more = r.sessions.length === PAGE;
    } finally {
      loadingMore = false;
    }
  }

  /** @type {ReturnType<typeof setTimeout> | undefined} */
  let timer;
  function reloadSoon() {
    clearTimeout(timer);
    timer = setTimeout(() => {
      loadProject();
      loadSessions().catch(() => {});
    }, 800);
  }

  onMount(() => {
    loadProject();
    loadSessions().catch(() => {});
    const off = onLiveEvent((e) => {
      if (e.type === 'resync' || (e.type === 'project' && e.id === id)) reloadSoon();
    });
    return () => {
      off();
      clearTimeout(timer);
    };
  });

  // Une session du projet qui démarre ou se ferme change la frise.
  let lastActive = '';
  $effect(() => {
    const key = active.map((s) => s.id).join(',');
    if (project && key !== lastActive) {
      if (lastActive !== '' || key !== '') reloadSoon();
      lastActive = key;
    }
  });

  const dateFmt = new Intl.DateTimeFormat('fr-FR', {
    day: 'numeric',
    month: 'long',
    year: 'numeric',
  });
  /** @param {string} iso */
  const day = (iso) => (iso ? dateFmt.format(new Date(iso)) : '');
  /** @param {string} p */
  const short = (p) => p.replace(/^\/(home|Users)\/[^/]+/, '~');
  const colors = ['--series-1', '--series-2', '--series-3', '--series-4'];
</script>

<a class="back" href="#/">← Accueil</a>

{#if error && !project}
  <p class="card">Projet introuvable ({error}).</p>
{:else if !project}
  <p class="muted">Chargement…</p>
{:else}
  <header class="card head">
    <div class="title">
      <h2>{project.name}</h2>
      {#if !project.registered}<span class="tag small">vu par les hooks</span>{/if}
    </div>
    {#if project.description}<p class="desc">{project.description}</p>{/if}
    {#if stack.length}
      <ul class="chips">
        {#each stack as s (s)}<li>{s}</li>{/each}
      </ul>
    {/if}
    {#if langs.length}
      <div class="langs" role="img" aria-label="Répartition des langages">
        {#each langs as l, i (l.name)}
          <span
            style:width="{l.pct}%"
            style:background="var({l.other ? '--series-other' : (colors[i] ?? '--series-other')})"
          ></span>
        {/each}
      </div>
      <ul class="lang-legend small">
        {#each langs as l, i (l.name)}
          <li>
            <span
              class="sw"
              style:background="var({l.other ? '--series-other' : (colors[i] ?? '--series-other')})"
            ></span>{l.name} <span class="muted">{Math.round(l.pct)} %</span>
          </li>
        {/each}
      </ul>
    {/if}
    <dl class="small">
      {#if project.web_url}
        <dt>Dépôt</dt>
        <dd>
          <a href={project.web_url} target="_blank" rel="noreferrer noopener">{project.key}</a>
        </dd>
      {:else}
        <dt>Clé</dt>
        <dd class="mono">{project.key}</dd>
      {/if}
      {#if project.commit_count}
        <dt>Commits</dt>
        <dd>
          {project.commit_count}{#if project.last_commit}&nbsp;· dernier {timeAgo(
              project.last_commit.ts,
              now,
            )} : {project.last_commit.subject}{/if}
        </dd>
      {/if}
      <dt>Sessions</dt>
      <dd>
        {project.sessions}{active.length ? ` dont ${active.length} en cours` : ''}{totalCost
          ? ` · ${formatCost(totalCost)} (équivalent API)`
          : ''}
      </dd>
      <dt>Suivi depuis</dt>
      <dd>{day(project.created_at)}</dd>
    </dl>
    {#if roots.length}
      <h3>Emplacements</h3>
      <ul class="roots small">
        {#each roots as r, i (r.machine + r.path)}
          <li>
            <button
              class="root"
              class:current={i === rootIndex}
              disabled={roots.length < 2 || !r.snapshot}
              onclick={() => (rootIndex = i)}
            >
              <span class="mono path">{r.machine}:{short(r.path)}</span>
              <span class="muted">
                {#if r.last_snapshot_at}
                  {r.branch ? r.branch + ' · ' : ''}instantané {timeAgo(r.last_snapshot_at, now)}
                {:else}
                  worktree, sans instantané
                {/if}
              </span>
            </button>
          </li>
        {/each}
      </ul>
      {#if roots.length > 1}
        <p class="muted small hint">
          Avancement, carte et TODO ci-dessous : emplacement en surbrillance.
        </p>
      {/if}
    {/if}
  </header>

  <div class="duo">
    <div class="col">
      <AnalysisCard {analyses} checkedPct={snap ? pct : null} {now} />

      {#if month}
        <section class="card">
          <h3>30 derniers jours</h3>
          <dl class="month">
            <div>
              <dt class="small muted">Coût estimé</dt>
              <dd>{formatCost(month.cost_usd)}</dd>
            </div>
            <div>
              <dt class="small muted">Sessions</dt>
              <dd>{month.sessions}</dd>
            </div>
            <div>
              <dt class="small muted">Travail de Claude</dt>
              <dd>{month.working_seconds > 0 ? formatDuration(month.working_seconds) : '—'}</dd>
            </div>
          </dl>
          {#if !(month.working_seconds > 0) && month.sessions > 0}
            <p class="small muted">
              Temps non connu : il est compté depuis le début du suivi en direct, et les sessions
              importées n'ont que leur coût.
            </p>
          {/if}
          <p class="links small">
            <a href={statsHref({ projet: id })}>Toutes les statistiques du projet →</a>
            <a href={historyHref({ project: String(id) })}>Historique du projet →</a>
          </p>
        </section>
      {/if}
    </div>
    {#if snap}
      <div class="col">
        <section class="card">
          <h3>Avancement</h3>
          {#if pct === null}
            <p class="muted small">
              Aucune case à cocher (<code>- [ ]</code>) dans les fichiers Markdown du dépôt.
            </p>
          {:else}
            <div class="progress">
              <div class="bar big" role="presentation"><span style:width="{pct}%"></span></div>
              <strong>{pct} %</strong>
            </div>
            <p class="small muted">{snap.checked} cases cochées sur {snap.total}</p>
            {#if curve.length}<ProgressCurve points={curve} />{/if}
            <div class="files">
              {#each files as f (f.file)}
                <details>
                  <summary>
                    <span class="mono">{f.file}</span>
                    <span class="muted small">{f.done}/{f.total}</span>
                  </summary>
                  {#each f.sections as s, j (j)}
                    <div class="section">
                      <div class="sec-head small">
                        <span>{s.title || '(sans titre)'}</span>
                        <span class="muted">{s.done}/{s.total}</span>
                      </div>
                      <div class="bar"><span style:width="{(100 * s.done) / s.total}%"></span></div>
                      {#if s.items.some((/** @type {any} */ it) => !it.done)}
                        <ul class="items small">
                          {#each s.items as it, k (k)}
                            {#if !it.done}<li>☐ {it.text}</li>{/if}
                          {/each}
                        </ul>
                      {/if}
                    </div>
                  {/each}
                </details>
              {/each}
            </div>
          {/if}
        </section>
      </div>
    {/if}
  </div>

  <div class="duo">
    <div class="col">
      <section class="card">
        <h3>Frise</h3>
        <ProjectTimeline {timeline} {now} />
      </section>
    </div>
    <div class="col">
      {#if snap}
        <section class="card">
          <h3>Carte du dépôt</h3>
          <RepoMap dirs={snap.dirs} fileCount={snap.file_count} />
          {#if snap.partial}
            <p class="muted small">Instantané partiel (dépôt très gros ou délai dépassé).</p>
          {/if}
        </section>

        <section class="card">
          <h3>TODO <span class="muted">({snap.todo_count})</span></h3>
          {#if !snap.todo_count}
            <p class="muted small">Aucun TODO ni FIXME dans le code suivi.</p>
          {:else}
            <details>
              <summary class="small">
                Voir {snap.todos?.length === snap.todo_count
                  ? 'la liste'
                  : `les ${snap.todos?.length ?? 0} premiers`}
              </summary>
              <ul class="todos small">
                {#each snap.todos ?? [] as t, i (i)}
                  <li><span class="mono muted">{t.path}:{t.line}</span> {t.text}</li>
                {/each}
              </ul>
            </details>
          {/if}
        </section>
      {:else}
        <p class="card muted small">
          Pas encore d'instantané détaillé : lance <code>projview</code> dans le dossier du projet.
        </p>
      {/if}
    </div>
  </div>

  <section class="card perms">
    <h3>Autorisations depuis projview</h3>
    <label class="switch">
      <input
        type="checkbox"
        checked={!!project.remote_permissions}
        disabled={permBusy}
        onchange={togglePermissions}
      />
      Répondre aux demandes d'autorisation depuis projview
    </label>
    <p class="muted small">
      {#if project.remote_permissions}
        Les sessions de ce projet affichent Autoriser / Refuser pendant 10 min ; la boîte de
        dialogue de Claude Code reste utilisable. Codex attend la réponse avant de proposer la
        validation locale.
      {:else}
        Désactivé. Il faut aussi <code>PROJVIEW_PERMISSIONS=1</code> et
        <code>projview install --permissions</code> (Claude Code) ou
        <code>projview install --codex --permissions</code> (Codex CLI sur Linux) sur la machine.
      {/if}
    </p>
  </section>

  <section>
    <h3 class="out">Sessions</h3>
    <div class="list">
      {#each active as s (s.id)}
        <SessionCard session={s} {now} />
      {/each}
      {#each pastShown as s (s.id)}
        <SessionCard session={s} {now} />
      {/each}
    </div>
    {#if active.length === 0 && pastShown.length === 0}
      <p class="muted small">Aucune session connue pour ce projet.</p>
    {/if}
    {#if more && past.length > 0}
      <button class="more" disabled={loadingMore} onclick={loadOlder}>
        {loadingMore ? 'Chargement…' : 'Sessions plus anciennes'}
      </button>
    {/if}
  </section>
{/if}

<style>
  .switch {
    display: flex;
    gap: 0.6rem;
    align-items: center;
    min-height: 44px;
    font-weight: 600;
  }
  .switch input {
    width: 1.3rem;
    height: 1.3rem;
  }
  .back {
    display: inline-block;
    margin-bottom: 0.75rem;
    text-decoration: none;
  }
  .card {
    margin-bottom: 0.9rem;
  }
  /* Grand écran : deux colonnes (analyse et chiffres à côté de l'avancement,
     frise à côté de la carte du dépôt) ; une seule sur téléphone. */
  @media (min-width: 1100px) {
    .duo {
      display: grid;
      grid-template-columns: repeat(2, minmax(0, 1fr));
      gap: 0 0.9rem;
      align-items: start;
    }
  }
  .head {
    display: grid;
    gap: 0.55rem;
  }
  .title {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 0.3rem 0.7rem;
  }
  h2 {
    margin: 0;
    font-size: 1.35rem;
    overflow-wrap: anywhere;
  }
  .links {
    display: flex;
    flex-wrap: wrap;
    gap: 0.3rem 1rem;
    margin: 0;
  }
  .month {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 0.5rem;
    margin: 0 0 0.4rem;
  }
  .month dd {
    margin: 0;
    font-size: 1.2rem;
    font-weight: 700;
    font-variant-numeric: tabular-nums;
  }
  h3 {
    margin: 0 0 0.5rem;
    font-size: 1rem;
  }
  h3.out {
    margin: 1.2rem 0 0.6rem;
  }
  .head h3 {
    margin: 0.3rem 0 0;
    font-size: 0.9rem;
  }
  .tag {
    background: var(--muted-bg);
    color: var(--muted-fg);
    border-radius: 999px;
    padding: 0.05rem 0.55rem;
  }
  .desc {
    margin: 0;
  }
  .langs {
    display: flex;
    gap: 2px;
    height: 10px;
  }
  .langs span {
    display: block;
    height: 100%;
    min-width: 3px;
    border-radius: 3px;
  }
  .lang-legend {
    display: flex;
    flex-wrap: wrap;
    gap: 0.2rem 0.9rem;
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .sw {
    display: inline-block;
    width: 10px;
    height: 10px;
    border-radius: 3px;
    margin-right: 0.3rem;
  }
  dl {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 0.25rem 0.8rem;
    margin: 0;
  }
  dt {
    color: var(--muted);
  }
  dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .roots {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    gap: 0.35rem;
  }
  .root {
    width: 100%;
    display: grid;
    gap: 0.1rem;
    text-align: left;
    background: var(--bg);
    color: var(--text);
    border: 1px solid var(--line);
    border-radius: 8px;
    padding: 0.4rem 0.6rem;
    font-size: inherit;
  }
  .root:disabled {
    cursor: default;
  }
  .root.current {
    border-color: var(--series-1);
    box-shadow: inset 0 0 0 1px var(--series-1);
  }
  .path {
    overflow-wrap: anywhere;
  }
  .hint {
    margin: 0;
  }
  .progress {
    display: grid;
    grid-template-columns: 1fr auto;
    align-items: center;
    gap: 0.7rem;
  }
  .bar.big {
    height: 12px;
  }
  .files {
    margin-top: 0.6rem;
    display: grid;
    gap: 0.3rem;
  }
  .files summary {
    cursor: pointer;
    display: flex;
    justify-content: space-between;
    gap: 0.5rem;
    overflow-wrap: anywhere;
  }
  .section {
    margin: 0.5rem 0 0.6rem 0.8rem;
  }
  .sec-head {
    display: flex;
    justify-content: space-between;
    gap: 0.5rem;
    margin-bottom: 0.2rem;
  }
  .items,
  .todos {
    margin: 0.3rem 0 0;
    padding-left: 0.2rem;
    list-style: none;
    display: grid;
    gap: 0.2rem;
  }
  .items li,
  .todos li {
    overflow-wrap: anywhere;
  }
  p {
    margin: 0.3rem 0 0;
  }
  .list {
    display: grid;
    gap: 0.75rem;
  }
  .more {
    margin-top: 0.8rem;
    width: 100%;
    padding: 0.6rem;
    border-radius: 10px;
    border: 1px solid var(--line);
    background: var(--card);
    color: var(--text);
  }
</style>
