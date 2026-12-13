<script>
  import { compare, countByStatus, few, shortDate, statusInfo } from '../lib/analyses.js';
  import { timeAgo } from '../lib/format.js';
  import { formatCost } from '../lib/usage.js';

  /** @type {{ analyses: any[], checkedPct: number | null, now: number }} */
  let { analyses, checkedPct, now } = $props();
  const last = $derived(analyses[0]);
  const r = $derived(last?.result);
  const diff = $derived(compare(analyses[0], analyses[1]));
  const counts = $derived(countByStatus(r?.milestones ?? []));
</script>

<section class="card analysis">
  <h3>Analyse</h3>
  {#if !last}
    <p class="muted small">
      Aucune analyse. Lance <code>projview analyse</code> dans le dossier du projet : Claude lit le dépôt
      et en tire la phase, les jalons, les risques et les prochaines étapes.
    </p>
  {:else}
    <p class="phase"><strong>{r.phase}</strong></p>
    <p class="muted small">
      {timeAgo(last.created_at, now)}{last.trigger === 'auto' ? ' · automatique' : ''}{last.model
        ? ' · ' + last.model.replace(/^claude-/, '')
        : ''} · {formatCost(last.cost_usd)} estimés
    </p>

    <div class="measures">
      <div>
        <div class="row small">
          <span>Avancement estimé par Claude</span><strong>{Math.round(r.progress_pct)} %</strong>
        </div>
        <div class="bar big" role="presentation">
          <span style:width="{r.progress_pct}%"></span>
        </div>
      </div>
      {#if checkedPct !== null}
        <div>
          <div class="row small muted">
            <span>Cases cochées dans le dépôt</span><span>{checkedPct} %</span>
          </div>
          <div class="bar thin" role="presentation">
            <span style:width="{checkedPct}%"></span>
          </div>
        </div>
      {/if}
    </div>

    {#if diff}
      <div class="diff small">
        <strong>Depuis le {diff.since}</strong> : {diff.deltaLabel}{#if diff.phaseChanged}, phase
          précédente « {diff.prevPhase} »{/if}.
        {#if diff.finished.length}<div>✓ Terminés : {few(diff.finished)}</div>{/if}
        {#if diff.started.length}<div>◐ Commencés : {few(diff.started)}</div>{/if}
        {#if diff.added.length}<div>+ Nouveaux : {few(diff.added)}</div>{/if}
        {#if diff.removed.length}<div>− Retirés : {few(diff.removed)}</div>{/if}
      </div>
    {/if}

    <p class="summary">{r.summary}</p>

    {#if r.milestones.length}
      <h4>
        Jalons <span class="muted small">
          {counts.done} faits · {counts.in_progress} en cours · {counts.todo} à faire
        </span>
      </h4>
      <ol class="milestones">
        {#each r.milestones as m, i (i)}
          {@const st = statusInfo(m.status)}
          <li class="st-{m.status}">
            <span class="icon" aria-hidden="true">{st.icon}</span>
            <div>
              <span class="title">{m.title}</span>
              <span class="label small">{st.label}</span>
              {#if m.evidence}<div class="muted small">{m.evidence}</div>{/if}
            </div>
          </li>
        {/each}
      </ol>
    {/if}

    {#if r.risks.length}
      <h4>Risques</h4>
      <ul>
        {#each r.risks as x, i (i)}<li>{x}</li>{/each}
      </ul>
    {/if}
    {#if r.next_steps.length}
      <h4>Prochaines étapes</h4>
      <ol>
        {#each r.next_steps as x, i (i)}<li>{x}</li>{/each}
      </ol>
    {/if}

    {#if analyses.length > 1}
      <details>
        <summary class="small">Historique ({analyses.length} analyses)</summary>
        <table class="small">
          <thead><tr><th>Date</th><th>Phase</th><th class="num">Estimé</th></tr></thead>
          <tbody>
            {#each analyses as a (a.id)}
              <tr>
                <td>{shortDate(a.created_at)}</td>
                <td>{a.result.phase}</td>
                <td class="num">{Math.round(a.result.progress_pct)} %</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </details>
    {/if}
  {/if}
</section>

<style>
  h3 {
    margin: 0 0 0.5rem;
    font-size: 1rem;
  }
  h4 {
    margin: 1rem 0 0.4rem;
    font-size: 0.95rem;
  }
  p {
    margin: 0.2rem 0;
  }
  .phase {
    font-size: 1.1rem;
  }
  .measures {
    display: grid;
    gap: 0.6rem;
    margin: 0.8rem 0;
  }
  .row {
    display: flex;
    justify-content: space-between;
    gap: 0.5rem;
    margin-bottom: 0.25rem;
  }
  .bar.big {
    height: 12px;
  }
  .bar.thin > span {
    background: var(--series-other);
  }
  .diff {
    padding: 0.5rem 0.7rem;
    border-radius: 0.5rem;
    background: var(--muted-bg);
    margin-bottom: 0.6rem;
  }
  .summary {
    line-height: 1.45;
  }
  .milestones {
    list-style: none;
    padding: 0;
    margin: 0;
    display: grid;
    gap: 0.45rem;
  }
  .milestones li {
    display: grid;
    grid-template-columns: 1.4rem 1fr;
    gap: 0.4rem;
    align-items: start;
  }
  .icon {
    font-weight: 700;
    text-align: center;
  }
  .st-done .icon,
  .st-done .label {
    color: var(--idle-fg);
  }
  .st-in_progress .icon,
  .st-in_progress .label {
    color: var(--working-fg);
  }
  .st-todo .icon,
  .st-todo .label {
    color: var(--muted);
  }
  .label {
    margin-left: 0.35rem;
    font-weight: 600;
  }
  ul,
  ol:not(.milestones) {
    margin: 0;
    padding-left: 1.3rem;
    display: grid;
    gap: 0.25rem;
  }
  details {
    margin-top: 1rem;
  }
  summary {
    cursor: pointer;
  }
  table {
    width: 100%;
    border-collapse: collapse;
    margin-top: 0.4rem;
  }
  th,
  td {
    text-align: left;
    padding: 0.25rem 0.4rem;
    border-bottom: 1px solid var(--line);
    vertical-align: top;
  }
  .num {
    text-align: right;
    white-space: nowrap;
  }
</style>
