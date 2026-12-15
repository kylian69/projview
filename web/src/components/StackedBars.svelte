<script>
  import { onMount, tick } from 'svelte';
  import { bucketLabel, bucketTitle } from '../lib/stats.js';
  import { axisCommon, css, escapeHtml, tooltipBase, watchChart } from '../lib/theme.js';

  /**
   * Barres empilées par jour ou par semaine, avec légende et vue en tableau.
   * @type {{
   *   buckets: string[],
   *   bucket: 'day' | 'week',
   *   series: { name: string, color: string, values: number[] }[],
   *   format: (v: number) => string,
   *   axis?: (v: number) => string,
   *   label: string,
   * }}
   */
  let { buckets, bucket, series, format, axis = format, label } = $props();

  /** @type {HTMLDivElement | undefined} */
  let el = $state();
  /** @type {any} */
  let echarts;
  /** @type {any} */
  let chart;

  const totals = $derived(
    buckets.map((_, i) => series.reduce((a, s) => a + (s.values[i] || 0), 0)),
  );

  function draw() {
    if (!echarts || !el) return;
    const card = css('--card');
    const common = axisCommon();
    if (!chart) chart = echarts.init(el, null, { renderer: 'canvas' });
    const last = series.length - 1;
    chart.setOption(
      {
        animation: false,
        grid: { left: 44, right: 8, top: 10, bottom: 22 },
        tooltip: {
          ...tooltipBase(),
          trigger: 'axis',
          axisPointer: {
            type: 'shadow',
            z: 0,
            shadowStyle: { color: css('--line'), opacity: 0.35 },
          },
          /** @param {any[]} ps */
          formatter: (ps) => {
            const i = ps[0]?.dataIndex ?? 0;
            const rows = ps
              .filter((p) => p.value > 0)
              .reverse()
              .map(
                (p) =>
                  `<span style="display:inline-block;width:8px;height:8px;border-radius:2px;background:${p.color};margin-right:6px"></span>${escapeHtml(p.seriesName)} <b>${escapeHtml(format(p.value))}</b>`,
              );
            const head = `${escapeHtml(bucketTitle(buckets[i], bucket))}${series.length > 1 ? ` · <b>${escapeHtml(format(totals[i]))}</b>` : ''}`;
            return [head, ...rows].join('<br>');
          },
        },
        xAxis: {
          type: 'category',
          data: buckets.map(bucketLabel),
          ...common,
          axisLabel: { ...common.axisLabel, hideOverlap: true },
          splitLine: { show: false },
        },
        yAxis: {
          type: 'value',
          ...common,
          splitNumber: 3,
          axisLabel: { ...common.axisLabel, formatter: (/** @type {number} */ v) => axis(v) },
        },
        series: series.map((s, k) => ({
          type: 'bar',
          name: s.name,
          stack: 'total',
          // Une valeur nulle n'est pas dessinée (sinon un trait de bordure reste visible).
          data: s.values.map((v) => (v > 0 ? v : null)),
          barMaxWidth: 22,
          // Écart de 2 px entre segments (bord couleur du fond), bout arrondi en haut de pile.
          itemStyle: {
            color: css(s.color),
            borderColor: card,
            borderWidth: 1,
            borderRadius: k === last ? [4, 4, 0, 0] : 0,
          },
          emphasis: { disabled: true },
        })),
      },
      true,
    );
  }

  $effect(() => {
    void buckets;
    void series;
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
</script>

{#if series.length > 1}
  <ul class="legend small">
    {#each series as s (s.name)}
      <li><span class="sw" style:background="var({s.color})"></span>{s.name}</li>
    {/each}
  </ul>
{/if}
<div class="chart" bind:this={el} role="img" aria-label={label}></div>
<details class="small">
  <summary>Voir en tableau</summary>
  <div class="scroll">
    <table>
      <thead>
        <tr>
          <th scope="col">{bucket === 'week' ? 'Semaine' : 'Jour'}</th>
          {#each series as s (s.name)}<th scope="col" class="num">{s.name}</th>{/each}
          {#if series.length > 1}<th scope="col" class="num">Total</th>{/if}
        </tr>
      </thead>
      <tbody>
        {#each buckets as b, i (b)}
          {#if totals[i] > 0}
            <tr>
              <th scope="row">{bucketTitle(b, bucket)}</th>
              {#each series as s (s.name)}<td class="num">{format(s.values[i] || 0)}</td>{/each}
              {#if series.length > 1}<td class="num">{format(totals[i])}</td>{/if}
            </tr>
          {/if}
        {/each}
      </tbody>
    </table>
  </div>
</details>

<style>
  .chart {
    width: 100%;
    min-width: 0;
    height: 170px;
  }
  .legend {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem 0.9rem;
    list-style: none;
    margin: 0.2rem 0 0.3rem;
    padding: 0;
  }
  .sw {
    display: inline-block;
    width: 0.65rem;
    height: 0.65rem;
    border-radius: 2px;
    margin-right: 0.35rem;
    vertical-align: -0.05rem;
  }
  details {
    margin-top: 0.3rem;
  }
  summary {
    cursor: pointer;
    color: var(--link);
    min-height: 32px;
    display: flex;
    align-items: center;
  }
  .scroll {
    overflow-x: auto;
  }
  table {
    border-collapse: collapse;
    width: 100%;
  }
  th,
  td {
    padding: 0.25rem 0.4rem;
    border-bottom: 1px solid var(--line);
    text-align: left;
    font-weight: normal;
    white-space: nowrap;
  }
  thead th {
    color: var(--muted);
  }
  .num {
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
</style>
