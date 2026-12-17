<script>
  import { onMount, tick } from 'svelte';
  import { formatCost } from '../lib/usage.js';
  import { modelName } from '../lib/format.js';
  import { prepareTimeline, timelineRows } from '../lib/projects.js';
  import { sessionHref } from '../lib/router.js';
  import {
    axisCommon,
    css,
    escapeHtml,
    timeAxisLabel,
    tooltipBase,
    watchChart,
  } from '../lib/theme.js';

  /** @type {{ timeline: any, now: number }} */
  let { timeline, now } = $props();

  /** @type {HTMLDivElement | undefined} */
  let el = $state();
  /** @type {any} */
  let echarts;
  /** @type {any} */
  let chart;

  // La frise est recalculée quand les données changent, pas à chaque tic d'horloge.
  let at = $state(Date.now());
  const tl = $derived(prepareTimeline(timeline, at));
  const rows = $derived(timelineRows(tl));
  const empty = $derived(tl.commits.length === 0 && tl.sessions.length === 0);

  const dateFmt = new Intl.DateTimeFormat('fr-FR', {
    day: 'numeric',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  });
  /** @param {number} t */
  const when = (t) => dateFmt.format(new Date(t));

  /** @param {number} ms */
  function duration(ms) {
    const m = Math.round(ms / 60000);
    if (m < 60) return `${m} min`;
    const h = Math.floor(m / 60);
    return h < 24 ? `${h} h ${String(m % 60).padStart(2, '0')}` : `${Math.round(h / 24)} j`;
  }

  /** @param {any} p */
  function tip(p) {
    if (p.seriesName === 'Commits') {
      const c = tl.commits[p.dataIndex];
      const s = c.session ? tl.sessions.find((x) => x.id === c.session) : null;
      return `<span class="mono">${escapeHtml(c.hash)}</span> · ${when(c.t)}<br><b>${escapeHtml(c.subject)}</b>${
        c.files ? `<br>${c.files} fichier${c.files > 1 ? 's' : ''}` : ''
      }${s ? `<br>Session : ${escapeHtml(s.title || '(sans titre)')}` : ''}`;
    }
    const s = tl.sessions[p.dataIndex];
    const meta = [s.machine, modelName(s.model), s.cost ? formatCost(s.cost) : ''];
    return [
      `<b>${escapeHtml(s.title || '(sans titre)')}</b>`,
      escapeHtml(`${when(s.start)} · ${s.open ? 'en cours' : duration(s.end - s.start)}`),
      escapeHtml(meta.filter(Boolean).join(' · ')),
      'Toucher pour ouvrir la session',
    ].join('<br>');
  }

  function draw() {
    if (!echarts || !el || empty) return;
    const s1 = css('--series-1');
    const s2 = css('--series-2');
    const card = css('--card');
    const common = axisCommon();
    const span = Math.max(tl.max - tl.min, 3600_000);
    const pad = span * 0.03;
    const nRows = tl.rows;
    if (!chart) {
      chart = echarts.init(el, null, { renderer: 'canvas' });
      chart.on('click', (/** @type {any} */ p) => {
        if (p.seriesName === 'Sessions') location.hash = sessionHref(tl.sessions[p.dataIndex].id);
      });
    }
    chart.setOption(
      {
        animation: false,
        grid: { left: 64, right: 12, top: 8, bottom: 24 },
        tooltip: { ...tooltipBase(), trigger: 'item', formatter: tip },
        dataZoom: [{ type: 'inside', filterMode: 'none' }],
        xAxis: {
          type: 'time',
          min: tl.min - pad,
          max: tl.max + pad,
          ...common,
          splitNumber: 4,
          axisLabel: {
            ...common.axisLabel,
            hideOverlap: true,
            formatter: timeAxisLabel(span),
          },
          splitLine: { show: true, lineStyle: { color: css('--line'), width: 1 } },
        },
        yAxis: {
          type: 'category',
          data: ['Commits', 'Sessions'],
          ...common,
          axisLine: { show: false },
          splitLine: { show: false },
          axisLabel: { ...common.axisLabel, color: css('--text') },
        },
        series: [
          {
            // Trait entre un commit et la session pendant laquelle il a été fait (F4).
            name: 'Liens',
            type: 'custom',
            silent: true,
            z: 1,
            data: tl.links.map((l) => [l.t, l.row]),
            encode: { x: 0 },
            /** @param {any} _ @param {any} api */
            renderItem: (_, api) => {
              const c = api.coord([api.value(0), 0]);
              const a = api.coord([api.value(0), 1]);
              const band = api.size([0, 1])[1] * 0.72;
              const h = Math.max(6, band / nRows - 2);
              const top = a[1] - band / 2 + api.value(1) * (band / nRows);
              return {
                type: 'line',
                shape: { x1: c[0], y1: c[1], x2: a[0], y2: top + h / 2 },
                style: { stroke: s2, lineWidth: 1, opacity: 0.55, lineDash: [3, 3] },
              };
            },
          },
          {
            name: 'Commits',
            type: 'scatter',
            data: tl.commits.map((c) => [c.t, 0]),
            symbolSize: 9,
            itemStyle: { color: s2, borderColor: card, borderWidth: 1.5 },
            emphasis: { scale: 1.4 },
          },
          {
            name: 'Sessions',
            type: 'custom',
            data: tl.sessions.map((s) => [s.start, s.end, s.row]),
            encode: { x: [0, 1], y: 2 },
            cursor: 'pointer',
            /** @param {any} _ @param {any} api */
            renderItem: (_, api) => {
              const a = api.coord([api.value(0), 1]);
              const b = api.coord([api.value(1), 1]);
              const band = api.size([0, 1])[1] * 0.72;
              const h = Math.max(6, band / nRows - 2);
              const top = a[1] - band / 2 + api.value(2) * (band / nRows);
              const x = Math.min(a[0], b[0]);
              const w = Math.max(6, Math.abs(b[0] - a[0]));
              return {
                type: 'rect',
                shape: { x, y: top, width: w, height: h, r: 3 },
                style: { fill: s1, stroke: card, lineWidth: 1 },
              };
            },
          },
        ],
      },
      true,
    );
  }

  $effect(() => {
    void tl;
    tick().then(draw);
  });

  onMount(() => {
    let alive = true;
    /** @type {() => void} */
    let stop = () => {};
    import('../lib/charts.js').then(async (m) => {
      if (!alive) return;
      echarts = m.echarts;
      await tick();
      if (el) stop = watchChart([el], () => chart?.resize(), draw);
      draw();
    });
    return () => {
      alive = false;
      stop();
      chart?.dispose();
      chart = undefined;
    };
  });

  // Les sessions en cours s'allongent avec l'heure : on suit l'horloge de la page.
  $effect(() => {
    if (now - at > 60_000 && tl.sessions.some((s) => s.open)) at = now;
  });
</script>

{#if empty}
  <p class="muted small">Ni commit ni session à placer sur la frise pour l'instant.</p>
{:else}
  <p class="legend small muted">
    <span class="dot"></span> commits ({tl.commits.length}) · <span class="seg"></span> sessions ({tl
      .sessions.length}), du début à la fin ; un pointillé relie un commit à sa session ; toucher
    une session l'ouvre. Pincer pour zoomer.
  </p>
  <div class="chart" style:height="{110 + tl.rows * 22}px" bind:this={el}></div>
  <details>
    <summary class="small">Voir en tableau ({rows.length} plus récents)</summary>
    <table class="small">
      <thead><tr><th>Date</th><th>Quoi</th><th>Détail</th></tr></thead>
      <tbody>
        {#each rows as r (r.key)}
          <tr>
            <td class="nowrap">{when(r.t)}</td>
            <td>{r.kind === 'commit' ? 'commit' : 'session'}</td>
            <td>
              {#if r.kind === 'session'}
                <a href={sessionHref(r.ref)}>{r.label}</a>
              {:else}
                <span class="mono">{r.ref}</span> {r.label}
              {/if}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </details>
{/if}

<style>
  .chart {
    width: 100%;
    min-width: 0;
  }
  .legend {
    margin: 0 0 0.2rem;
  }
  .dot,
  .seg {
    display: inline-block;
    vertical-align: middle;
  }
  .dot {
    width: 9px;
    height: 9px;
    border-radius: 50%;
    background: var(--series-2);
  }
  .seg {
    width: 18px;
    height: 8px;
    border-radius: 3px;
    background: var(--series-1);
  }
  details {
    margin-top: 0.4rem;
  }
  table {
    width: 100%;
    border-collapse: collapse;
  }
  th,
  td {
    text-align: left;
    padding: 0.2rem 0.3rem;
    border-bottom: 1px solid var(--line);
    vertical-align: top;
    overflow-wrap: anywhere;
  }
  .nowrap {
    white-space: nowrap;
  }
</style>
