<script>
  import AgentFilter from './AgentFilter.svelte';
  import Heatmap from './Heatmap.svelte';
  import StackedBars from './StackedBars.svelte';
  import { agentLabel } from '../lib/agents.js';
  import { api, AuthError } from '../lib/api.js';
  import { modelName } from '../lib/format.js';
  import { live } from '../lib/live.svelte.js';
  import { projectHref, statsHref } from '../lib/router.js';
  import {
    bucketTitle,
    costSeries,
    delta,
    filterParams,
    formatDuration,
    parseFilters,
    PERIODS,
    share,
    SLOT_COLORS,
    statsQuery,
    toolName,
    waitSeries,
    WAIT_REASONS,
  } from '../lib/stats.js';
  import { formatCost, formatTokens } from '../lib/usage.js';

  /** @type {{ query: string }} */
  let { query } = $props();

  const filters = $derived(parseFilters(query));
  /** @type {any} */
  let st = $state(null);
  let loading = $state(false);
  let error = $state('');
  let seq = 0;

  async function load(/** @type {string} */ q) {
    const mine = ++seq;
    loading = true;
    try {
      const r = await api(`/api/stats${q ? `?${q}` : ''}`);
      if (mine !== seq) return;
      st = r;
      error = '';
    } catch (e) {
      if (mine !== seq) return;
      if (e instanceof AuthError) live.auth = 'needed';
      error = e instanceof Error ? e.message : String(e);
    } finally {
      if (mine === seq) loading = false;
    }
  }

  $effect(() => {
    load(statsQuery(filters, new Date()));
  });

  /** @param {Partial<{ period: string, project: string, machine: string, agent: string }>} change */
  function go(change) {
    location.hash = statsHref(filterParams({ ...filters, ...change }));
  }

  const t = $derived(st?.totals);
  const h = $derived(st?.highlights);
  const prev = $derived(st?.previous);
  const cost = $derived(st ? costSeries(st) : []);
  const waits = $derived(st ? waitSeries(st) : []);
  const projects = $derived(
    [...(live.projects ?? [])].sort((/** @type {any} */ a, /** @type {any} */ b) =>
      a.name.localeCompare(b.name, 'fr'),
    ),
  );
  const modelTotal = $derived(
    st ? st.models.reduce((/** @type {number} */ a, /** @type {any} */ m) => a + m.cost_usd, 0) : 0,
  );
  const sinceFmt = new Intl.DateTimeFormat('fr-FR', { day: 'numeric', month: 'long' });
  /** @param {string} d */
  const since = (d) => (d ? sinceFmt.format(new Date(`${d}T12:00:00`)) : '');
  const minutes = (/** @type {number} */ v) => formatDuration(v * 60);
  const axisMinutes = (/** @type {number} */ v) =>
    v >= 60 ? `${Math.round(v / 60)} h` : `${Math.round(v)} min`;
  const axisCost = (/** @type {number} */ v) => `${Math.round(v)} $`;
  /** @param {number} n @param {string} one @param {string} many */
  const count = (n, one, many) => `${n} ${n > 1 ? many : one}`;
</script>

<a class="back" href="#/">← Accueil</a>
<h2>Statistiques</h2>

<div class="filters" role="group" aria-label="Filtres">
  <div class="seg" role="radiogroup" aria-label="Période">
    {#each PERIODS as p (p.key)}
      <button
        role="radio"
        aria-checked={filters.period === p.key}
        class:on={filters.period === p.key}
        onclick={() => go({ period: p.key })}
      >
        {p.label}
      </button>
    {/each}
  </div>
  <AgentFilter value={filters.agent ?? ''} onchange={(agent) => go({ agent })} />
  <label class="small">
    <span class="sr">Projet</span>
    <select value={filters.project} onchange={(e) => go({ project: e.currentTarget.value })}>
      <option value="">Tous les projets</option>
      {#each projects as p (p.id)}<option value={String(p.id)}>{p.name}</option>{/each}
      <option value="none">Hors projet</option>
    </select>
  </label>
  {#if st && (st.machines.length > 1 || filters.machine)}
    <label class="small">
      <span class="sr">Machine</span>
      <select value={filters.machine} onchange={(e) => go({ machine: e.currentTarget.value })}>
        <option value="">Toutes les machines</option>
        {#each st.machines as m (m)}<option value={m}>{m}</option>{/each}
      </select>
    </label>
  {/if}
</div>

{#if error}<p class="card error small">Erreur : {error}</p>{/if}

{#if !st}
  <p class="muted">Chargement…</p>
{:else}
  <div class="body" class:dim={loading}>
    <p class="small muted range">
      {bucketTitle(st.from, 'day')} → {bucketTitle(st.to, 'day')}{prev
        ? ' · écart avec la période précédente'
        : ''}
    </p>

    <section class="tiles">
      {#snippet tile(
        /** @type {string} */ label,
        /** @type {string} */ value,
        /** @type {number} */ cur,
        /** @type {number | undefined} */ before,
        /** @type {string} */ note,
      )}
        {@const d = delta(cur, before)}
        <div class="card tile">
          <span class="label small muted">{label}</span>
          <span class="value">{value}</span>
          {#if d}<span class="delta small" title="Période précédente">
              {d.dir === 'up' ? '▲' : d.dir === 'down' ? '▼' : ''}
              {d.label}
            </span>{/if}
          {#if note}<span class="note small muted">{note}</span>{/if}
        </div>
      {/snippet}
      {@render tile(
        'Coût estimé',
        formatCost(t.cost_usd),
        t.cost_usd,
        prev?.cost_usd,
        "au tarif de l'API, pas ta facture d'abonnement",
      )}
      {@render tile('Sessions', String(t.sessions), t.sessions, prev?.sessions, '')}
      {@render tile('Prompts', String(t.prompts), t.prompts, prev?.prompts, '')}
      {@render tile(
        "Travail de l'agent",
        formatDuration(t.working_seconds),
        t.working_seconds,
        prev?.working_seconds,
        '',
      )}
      {@render tile(
        "L'agent t'a attendu",
        formatDuration(t.waiting_seconds),
        t.waiting_seconds,
        prev?.waiting_seconds,
        t.waits ? `réponse médiane ${formatDuration(t.response_median_seconds)}` : '',
      )}
      {@render tile(
        'Lu dans le cache',
        `${Math.round(t.cache_rate * 100)} %`,
        t.cache_rate,
        prev?.cache_rate,
        `${formatTokens(t.cache_read)} tokens`,
      )}
    </section>
    {#if st.counts_since && st.counts_since > st.from}
      <p class="small muted">
        Prompts, temps et outils sont comptés depuis le {since(st.counts_since)}, début du suivi en
        direct ; avant, seul le coût des sessions importées est connu.
      </p>
    {/if}

    <section class="card">
      <h3>Coût par {st.bucket === 'week' ? 'semaine' : 'jour'}</h3>
      {#if cost.length}
        <StackedBars
          buckets={st.buckets}
          bucket={st.bucket}
          series={cost}
          format={formatCost}
          axis={axisCost}
          label="Coût estimé par {st.bucket === 'week' ? 'semaine' : 'jour'} et par projet"
        />
      {:else}
        <p class="muted small">Aucune consommation sur la période.</p>
      {/if}
    </section>

    <section class="card">
      <h3>Par projet</h3>
      {#if st.projects.length}
        <div class="scroll">
          <table>
            <thead>
              <tr>
                <th scope="col">Projet</th>
                <th scope="col" class="num">Coût</th>
                <th scope="col" class="num">Sessions</th>
                <th scope="col" class="num opt">Prompts</th>
                <th scope="col" class="num">Travail</th>
                <th scope="col" class="num opt">Commits</th>
                <th scope="col" class="num opt">/ session</th>
              </tr>
            </thead>
            <tbody>
              {#each st.projects as p (p.id)}
                <tr>
                  <th scope="row">
                    <span class="sw" style:background="var({SLOT_COLORS[p.slot] ?? SLOT_COLORS[0]})"
                    ></span>
                    {#if p.id > 0}<a href={projectHref(p.id)}>{p.name}</a>{:else}{p.name}{/if}
                  </th>
                  <td class="num">{formatCost(p.cost_usd)}</td>
                  <td class="num">{p.sessions}</td>
                  <td class="num opt">{p.prompts}</td>
                  <td class="num">{formatDuration(p.working_seconds)}</td>
                  <td class="num opt">{p.commits}</td>
                  <td class="num opt">{p.sessions ? formatCost(p.cost_usd / p.sessions) : '—'}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {:else}
        <p class="muted small">Aucun projet actif sur la période.</p>
      {/if}
    </section>

    <section class="card">
      <h3>Quand tu travailles</h3>
      <p class="small muted sub">Messages des agents par jour de la semaine et par heure.</p>
      <Heatmap heatmap={st.heatmap} />
    </section>

    <section class="card">
      <h3>Attentes</h3>
      <p class="small muted sub">
        Temps où l’agent attendait ta réponse (une attente de plus de 12 h n'est pas comptée).
      </p>
      {#if waits.length}
        <ul class="waits small">
          {#each WAIT_REASONS as r (r.key)}
            {@const w = st.waits.find((/** @type {any} */ x) => x.reason === r.key)}
            {#if w?.count}
              <li>
                <span class="sw" style:background="var({r.color})"></span>
                <b>{r.label}</b> : {count(w.count, 'fois', 'fois')}, {formatDuration(w.seconds)} en tout,
                réponse médiane {formatDuration(w.median_seconds)}
              </li>
            {/if}
          {/each}
        </ul>
        <StackedBars
          buckets={st.buckets}
          bucket={st.bucket}
          series={waits}
          format={minutes}
          axis={axisMinutes}
          label="Temps d'attente par motif et par {st.bucket === 'week' ? 'semaine' : 'jour'}"
        />
      {:else}
        <p class="muted small">Aucune attente sur la période.</p>
      {/if}
    </section>

    <section class="card">
      <h3>Agents, modèles et sous-agents</h3>
      {#if st.agents.length > 1}
        <ul class="meters small">
          {#each st.agents as a (a.agent)}
            <li>
              <span class="name">{agentLabel(a.agent)}</span>
              <span class="bar"><span style:width="{share(a.cost_usd, t.cost_usd)}%"></span></span>
              <span class="num">
                {formatCost(a.cost_usd)} · {count(a.sessions, 'session', 'sessions')} ·
                {formatTokens(a.tokens)}
              </span>
            </li>
          {/each}
        </ul>
      {/if}
      {#if st.models.length}
        <ul class="meters small">
          {#each st.models as m (m.model)}
            <li>
              <span class="name">{modelName(m.model)}</span>
              <span class="bar"><span style:width="{share(m.cost_usd, modelTotal)}%"></span></span>
              <span class="num">{formatCost(m.cost_usd)} · {share(m.cost_usd, modelTotal)} %</span>
            </li>
          {/each}
        </ul>
        <p class="small">
          Sous-agents : <b>{formatCost(st.subagent_cost_usd)}</b>, soit {share(
            st.subagent_cost_usd,
            t.cost_usd,
          )} % du coût.
          {#if t.cost_unknown}<span class="muted">
              {count(t.cost_unknown, 'message', 'messages')} sans tarif connu.
            </span>{/if}
        </p>
      {:else}
        <p class="muted small">Aucune consommation sur la période.</p>
      {/if}
    </section>

    <section class="card">
      <h3>Outils</h3>
      {#if st.tools.length}
        <div class="scroll">
          <table>
            <thead>
              <tr>
                <th scope="col">Outil</th>
                <th scope="col" class="num">Appels</th>
                <th scope="col" class="num">Échecs</th>
                <th scope="col" class="num">Taux</th>
              </tr>
            </thead>
            <tbody>
              {#each st.tools as x (x.tool)}
                <tr>
                  <th scope="row" class="tool" title={x.tool}>{toolName(x.tool)}</th>
                  <td class="num">{x.calls}</td>
                  <td class="num">{x.failures || '—'}</td>
                  <td class="num">{x.failures ? `${share(x.failures, x.calls)} %` : '—'}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {:else}
        <p class="muted small">Aucun appel d'outil sur la période.</p>
      {/if}
    </section>

    <section class="card">
      <h3>Faits marquants</h3>
      <dl class="small facts">
        <dt>Compactions</dt>
        <dd>{h.compactions}</dd>
        <dt>Limites d'usage atteintes</dt>
        <dd>
          {h.limits}{h.resumes
            ? ` · ${count(h.resumes, 'reprise automatique', 'reprises automatiques')}`
            : ''}
        </dd>
        <dt>Demandes d'autorisation</dt>
        <dd>
          {h.permissions}{h.permissions_projview
            ? ` · ${h.permissions_projview} répondues depuis projview`
            : ''}
        </dd>
        <dt>Erreurs d'API</dt>
        <dd>{h.errors}</dd>
        {#if h.interrupts}
          <dt>Outils interrompus</dt>
          <dd>{h.interrupts}</dd>
        {/if}
        <dt>Versions de Claude Code</dt>
        <dd>
          {h.versions.length
            ? h.versions.map((/** @type {any} */ v) => `${v.name} (${v.count})`).join(', ')
            : '—'}
        </dd>
      </dl>
    </section>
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
    margin: 0 0 0.4rem;
    font-size: 1rem;
  }
  .sub {
    margin: -0.2rem 0 0.5rem;
  }
  .filters {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    align-items: center;
    margin-bottom: 0.6rem;
  }
  .seg {
    display: inline-flex;
    border: 1px solid var(--line);
    border-radius: 8px;
    overflow: hidden;
  }
  .seg button {
    border: 0;
    border-radius: 0;
    background: var(--card);
    color: var(--text);
    min-height: 40px;
    padding: 0 0.6rem;
    font-size: 0.85rem;
  }
  .seg button + button {
    border-left: 1px solid var(--line);
  }
  .seg button.on {
    background: var(--series-1);
    color: #fff;
    font-weight: 600;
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
  .sr {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip: rect(0 0 0 0);
  }
  .body {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    transition: opacity 0.15s;
  }
  .body > p {
    margin: 0;
  }
  .dim {
    opacity: 0.55;
  }
  .tiles {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(10rem, 1fr));
    gap: 0.5rem;
  }
  .tile {
    display: flex;
    flex-direction: column;
    gap: 0.1rem;
    margin: 0;
  }
  .value {
    font-size: 1.45rem;
    font-weight: 700;
    font-variant-numeric: tabular-nums;
  }
  .delta {
    color: var(--muted-fg);
  }
  .note {
    line-height: 1.25;
  }
  section.card {
    margin: 0;
    min-width: 0;
  }
  .scroll {
    overflow-x: auto;
  }
  /* Téléphone : colonnes secondaires du tableau par projet masquées. */
  @media (max-width: 480px) {
    .opt {
      display: none;
    }
  }
  table {
    border-collapse: collapse;
    width: 100%;
    font-size: 0.85rem;
  }
  th,
  td {
    padding: 0.35rem 0.4rem;
    border-bottom: 1px solid var(--line);
    text-align: left;
    font-weight: normal;
    white-space: nowrap;
  }
  thead th {
    color: var(--muted);
    font-size: 0.8rem;
  }
  .num {
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  tbody th {
    white-space: normal;
    min-width: 7rem;
  }
  .tool {
    max-width: 12rem;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .sw {
    display: inline-block;
    width: 0.65rem;
    height: 0.65rem;
    border-radius: 2px;
    margin-right: 0.35rem;
    vertical-align: -0.05rem;
  }
  .waits {
    list-style: none;
    padding: 0;
    margin: 0 0 0.4rem;
  }
  .meters {
    list-style: none;
    padding: 0;
    margin: 0 0 0.5rem;
    display: grid;
    gap: 0.35rem;
  }
  .meters li {
    display: grid;
    grid-template-columns: 6.5rem 1fr auto;
    gap: 0.5rem;
    align-items: center;
  }
  .meters .name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .bar {
    height: 8px;
    border-radius: 4px;
    background: var(--muted-bg);
    overflow: hidden;
  }
  .bar span {
    display: block;
    height: 100%;
    border-radius: 4px;
    background: var(--series-1);
  }
  .facts {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 0.3rem 0.8rem;
    margin: 0;
  }
  .facts dt {
    color: var(--muted);
  }
  .facts dd {
    margin: 0;
  }
  .error {
    color: var(--error-fg);
  }
</style>
