<script>
  import { onMount, tick } from 'svelte';
  import { api } from '../lib/api.js';
  import { clock } from '../lib/format.js';
  import { axisCost, formatCost, formatTokens, prepareSeries } from '../lib/usage.js';

  /** @type {{ id: string, session: any }} */
  let { id, session } = $props();

  /** @type {HTMLDivElement | undefined} */
  let ctxEl = $state();
  /** @type {HTMLDivElement | undefined} */
  let costEl = $state();
  /** @type {ReturnType<typeof prepareSeries> | null} */
  let data = $state(null);
  /** @type {any} */
  let raw = $state(null);
  let failed = $state(false);

  /** @type {any} */
  let echarts;
  /** @type {any[]} */
  let charts = [];

  async function load() {
    try {
      raw = await api(`/api/sessions/${encodeURIComponent(id)}/usage`);
      data = prepareSeries(raw);
      failed = false;
      // Laisser Svelte afficher le bloc (masqué tant qu'il n'y a rien) avant de
      // dessiner : un graphique créé dans un bloc masqué prend une largeur fausse.
      await tick();
      draw();
    } catch {
      failed = true;
    }
  }

  /** @param {string} name */
  function css(name) {
    return getComputedStyle(document.documentElement).getPropertyValue(name).trim();
  }

  function axisCommon() {
    const muted = css('--muted');
    const line = css('--line');
    return {
      axisLine: { lineStyle: { color: line } },
      axisTick: { show: false },
      axisLabel: { color: muted, fontSize: 11 },
      splitLine: { lineStyle: { color: line, width: 1 } },
    };
  }

  function tooltip(/** @type {(v: number) => string} */ fmt) {
    return {
      trigger: 'axis',
      confine: true,
      backgroundColor: css('--card'),
      borderColor: css('--line'),
      textStyle: { color: css('--text'), fontSize: 12 },
      axisPointer: { type: 'line', lineStyle: { color: css('--muted') } },
      /** @param {any} ps */
      formatter: (ps) => {
        const p = Array.isArray(ps) ? ps.find((x) => x.value?.[1] != null) : ps;
        if (!p || p.value?.[1] == null) return '';
        return `${clock(new Date(p.value[0]).toISOString())}<br><b>${fmt(p.value[1])}</b>`;
      },
    };
  }

  function draw() {
    if (!echarts || !data || !ctxEl || !costEl) return;
    const series1 = css('--series-1');
    const muted = css('--muted');
    const limit = session?.context_limit || 0;
    const maxCost = data.cost.length ? data.cost[data.cost.length - 1][1] : 0;
    const maxCtx = Math.max(limit, ...data.context.map((p) => p[1]), 1);
    const grid = { left: 48, right: 14, top: 14, bottom: 22, containLabel: false };
    const common = axisCommon();
    const xAxis = {
      type: 'time',
      ...common,
      splitNumber: 4,
      axisLabel: { ...common.axisLabel, hideOverlap: true },
      splitLine: { show: false },
    };

    if (!charts[0]) charts[0] = echarts.init(ctxEl, null, { renderer: 'canvas' });
    if (!charts[1]) charts[1] = echarts.init(costEl, null, { renderer: 'canvas' });
    charts[0].setOption(
      {
        animation: false,
        grid: { ...grid, top: 18 },
        tooltip: tooltip((v) => `${formatTokens(v)} tokens`),
        dataZoom: [{ type: 'inside' }],
        xAxis,
        yAxis: {
          type: 'value',
          max: Math.ceil((maxCtx * 1.05) / 50_000) * 50_000,
          ...axisCommon(),
          axisLabel: {
            color: muted,
            fontSize: 11,
            formatter: (/** @type {number} */ v) => formatTokens(v),
          },
        },
        series: [
          {
            type: 'line',
            name: 'Contexte',
            data: data.context,
            connectNulls: false,
            showSymbol: data.context.length < 2,
            symbolSize: 8,
            lineStyle: { width: 2, color: series1 },
            itemStyle: { color: series1 },
            markLine: {
              silent: true,
              symbol: 'none',
              label: { color: muted, fontSize: 11 },
              data: [
                ...(limit
                  ? [
                      {
                        yAxis: limit,
                        lineStyle: { type: 'dashed', color: muted, width: 1 },
                        label: {
                          formatter: `auto-compaction ${formatTokens(limit)}`,
                          position: 'insideEndTop',
                        },
                      },
                    ]
                  : []),
                // Pas d'étiquette par compaction : proches, elles se chevauchent.
                // La légende sous le titre les nomme.
                ...data.compactions.map((c) => ({
                  xAxis: c.t,
                  lineStyle: { type: 'dotted', color: muted, width: 1 },
                  label: { show: false },
                })),
              ],
            },
          },
        ],
      },
      true,
    );
    charts[1].setOption(
      {
        animation: false,
        grid: { ...grid, top: 10 },
        tooltip: tooltip((v) => formatCost(v)),
        dataZoom: [{ type: 'inside' }],
        xAxis,
        yAxis: {
          type: 'value',
          ...axisCommon(),
          axisLabel: {
            color: muted,
            fontSize: 11,
            formatter: (/** @type {number} */ v) => axisCost(v, maxCost),
          },
        },
        series: [
          {
            type: 'line',
            name: 'Coût cumulé',
            data: data.cost,
            showSymbol: data.cost.length < 2,
            symbolSize: 8,
            step: 'end',
            lineStyle: { width: 2, color: series1 },
            itemStyle: { color: series1 },
          },
        ],
      },
      true,
    );
    echarts.connect(charts);
  }

  // Recharger la courbe quand la session change (nouveaux messages, compaction).
  /** @type {ReturnType<typeof setTimeout> | undefined} */
  let timer;
  let lastKey = '';
  $effect(() => {
    const key = `${session?.messages}|${session?.context_at}|${session?.context_limit}`;
    if (!echarts || key === lastKey) return;
    lastKey = key;
    clearTimeout(timer);
    timer = setTimeout(load, 1500);
  });

  onMount(() => {
    let alive = true;
    const resize = () => charts.forEach((c) => c.resize());
    // Suivre la largeur réelle des blocs (affichage tardif, rotation, panneau).
    const observer = new ResizeObserver(resize);
    if (ctxEl) observer.observe(ctxEl);
    if (costEl) observer.observe(costEl);
    const scheme = window.matchMedia('(prefers-color-scheme: dark)');
    const retheme = () => draw();
    window.addEventListener('resize', resize);
    scheme.addEventListener('change', retheme);
    import('../lib/charts.js').then((m) => {
      if (!alive) return;
      echarts = m.echarts;
      lastKey = `${session?.messages}|${session?.context_at}|${session?.context_limit}`;
      load();
    });
    return () => {
      alive = false;
      clearTimeout(timer);
      observer.disconnect();
      window.removeEventListener('resize', resize);
      scheme.removeEventListener('change', retheme);
      charts.forEach((c) => c.dispose());
      charts = [];
    };
  });

  const rows = $derived((raw?.points ?? []).slice(-50).reverse());
</script>

{#if failed}
  <p class="muted small">Courbe indisponible.</p>
{:else if data && data.cost.length === 0}
  <p class="muted small">Pas encore de consommation reçue pour cette session.</p>
{/if}
<div class="charts" class:hidden={!data || data.cost.length === 0}>
  <h4>Contexte (tokens, conversation principale)</h4>
  {#if data?.compactions.length}
    <p class="muted small legend">
      Pointillés verticaux : {data.compactions.length === 1
        ? '1 compaction'
        : `${data.compactions.length} compactions`} ; tirets : seuil d'auto-compaction. La courbe s'interrompt
      aux compactions et après une pause de plus d'une heure.
    </p>
  {/if}
  <div class="chart ctx" bind:this={ctxEl}></div>
  <h4>
    Coût cumulé <span class="muted">
      (équivalent API{data?.subagentMessages ? `, sous-agents compris` : ''})
    </span>
  </h4>
  <div class="chart cost" bind:this={costEl}></div>
  {#if raw?.sampled}
    <p class="muted small">{raw.total} messages : courbe allégée.</p>
  {/if}
  <details>
    <summary class="small">Voir en tableau (50 derniers messages)</summary>
    <table class="small">
      <thead>
        <tr><th>Heure</th><th>Contexte</th><th>Sortie</th><th>Coût cumulé</th></tr>
      </thead>
      <tbody>
        {#each rows as p, i (i)}
          <tr>
            <td class="mono">{clock(p.ts)}</td>
            <td>{p.sidechain ? 'sous-agent' : formatTokens(p.context)}</td>
            <td>{formatTokens(p.output)}</td>
            <td>{formatCost(p.cum_cost)}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  </details>
</div>

<style>
  .charts.hidden {
    display: none;
  }
  h4 {
    margin: 0.6rem 0 0.2rem;
    font-size: 0.85rem;
    font-weight: 600;
  }
  .chart {
    width: 100%;
    min-width: 0;
  }
  .legend {
    margin: 0 0 0.2rem;
  }
  .ctx {
    height: 210px;
  }
  .cost {
    height: 140px;
  }
  details {
    margin-top: 0.5rem;
  }
  table {
    width: 100%;
    border-collapse: collapse;
    font-variant-numeric: tabular-nums;
  }
  th,
  td {
    text-align: right;
    padding: 0.2rem 0.3rem;
    border-bottom: 1px solid var(--line);
  }
  th:first-child,
  td:first-child {
    text-align: left;
  }
  p {
    margin: 0.3rem 0 0;
  }
</style>
