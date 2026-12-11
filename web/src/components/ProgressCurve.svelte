<script>
  import { onMount, tick } from 'svelte';
  import { axisCommon, css, timeAxisLabel, tooltipBase, watchChart } from '../lib/theme.js';

  /** @type {{ points: [number, number][] }} */
  let { points } = $props();

  /** @type {HTMLDivElement | undefined} */
  let el = $state();
  /** @type {any} */
  let echarts;
  /** @type {any} */
  let chart;
  const full = new Intl.DateTimeFormat('fr-FR', {
    day: 'numeric',
    month: 'short',
    hour: '2-digit',
    minute: '2-digit',
  });

  function draw() {
    if (!echarts || !el || points.length < 2) return;
    const s1 = css('--series-1');
    const common = axisCommon();
    if (!chart) chart = echarts.init(el, null, { renderer: 'canvas' });
    chart.setOption(
      {
        animation: false,
        grid: { left: 40, right: 12, top: 10, bottom: 22 },
        tooltip: {
          ...tooltipBase(),
          trigger: 'axis',
          axisPointer: { type: 'line', lineStyle: { color: css('--muted') } },
          /** @param {any} ps */
          formatter: (ps) => {
            const p = Array.isArray(ps) ? ps[0] : ps;
            return `${full.format(new Date(p.value[0]))}<br><b>${p.value[1]} %</b>`;
          },
        },
        xAxis: {
          type: 'time',
          ...common,
          splitNumber: 3,
          splitLine: { show: false },
          axisLabel: {
            ...common.axisLabel,
            hideOverlap: true,
            formatter: timeAxisLabel(points[points.length - 1][0] - points[0][0]),
          },
        },
        yAxis: {
          type: 'value',
          min: 0,
          max: 100,
          interval: 50,
          ...common,
          axisLabel: { ...common.axisLabel, formatter: '{value} %' },
        },
        series: [
          {
            type: 'line',
            name: 'Cases cochées',
            data: points,
            step: 'end',
            showSymbol: points.length < 20,
            symbolSize: 8,
            lineStyle: { width: 2, color: s1 },
            itemStyle: { color: s1, borderColor: css('--card'), borderWidth: 1.5 },
          },
        ],
      },
      true,
    );
  }

  $effect(() => {
    void points;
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

<h4>Cases cochées dans le temps</h4>
<div class="chart" bind:this={el}></div>

<style>
  h4 {
    margin: 0.8rem 0 0.2rem;
    font-size: 0.85rem;
    font-weight: 600;
  }
  .chart {
    width: 100%;
    min-width: 0;
    height: 130px;
  }
</style>
