<script>
  import { onMount, tick } from 'svelte';
  import {
    activityBins,
    activityClass,
    activityLegend,
    activityStep,
    repoTree,
  } from '../lib/projects.js';
  import { css, escapeHtml, inkFor, tooltipBase, watchChart } from '../lib/theme.js';

  /** @type {{ dirs: any[] | undefined, fileCount: number }} */
  let { dirs, fileCount } = $props();

  /** @type {HTMLDivElement | undefined} */
  let el = $state();
  /** @type {any} */
  let echarts;
  /** @type {any} */
  let chart;

  const tree = $derived(repoTree(dirs));
  // Les classes de couleur sont calculées sur les dossiers du premier niveau :
  // un même nombre de modifications a la même couleur à toutes les profondeurs.
  const bins = $derived(activityBins(Math.max(0, ...tree.children.map((c) => c.recent))));
  const top = $derived(
    (dirs ?? [])
      .slice()
      .sort((a, b) => b.files - a.files)
      .slice(0, 30),
  );

  const legend = $derived(activityLegend(bins));

  /** @param {any} n @returns {any} */
  function paint(n) {
    const color = css(`--seq-${activityStep(activityClass(n.recent, bins), bins)}`);
    return {
      name: n.name,
      value: n.value,
      path: n.path,
      recent: n.recent,
      itemStyle: { color },
      label: { color: inkFor(color) },
      upperLabel: { color: inkFor(color) },
      children: n.children?.map(paint),
    };
  }

  function draw() {
    if (!echarts || !el || tree.children.length === 0) return;
    const card = css('--card');
    const text = css('--text');
    const muted = css('--muted');
    if (!chart) chart = echarts.init(el, null, { renderer: 'canvas' });
    chart.setOption(
      {
        animation: false,
        tooltip: {
          ...tooltipBase(),
          trigger: 'item',
          /** @param {any} p */
          formatter: (p) => {
            const d = p.data ?? {};
            const path = d.path ? `${d.path}/` : '(racine)';
            const label = d.name === '(fichiers)' ? `fichiers posés dans ${path}` : path;
            return `<b>${escapeHtml(label)}</b><br>${d.value} fichier${d.value > 1 ? 's' : ''}<br>${
              d.recent || 0
            } modification${d.recent > 1 ? 's' : ''} en 30 jours`;
          },
        },
        series: [
          {
            type: 'treemap',
            name: 'Dépôt',
            data: tree.children.map(paint),
            left: 0,
            right: 0,
            top: 0,
            bottom: 28,
            roam: false,
            leafDepth: 1,
            nodeClick: 'zoomToNode',
            sort: 'desc',
            label: { show: true, fontSize: 11, overflow: 'truncate' },
            upperLabel: { show: false },
            itemStyle: { borderColor: card, borderWidth: 2, gapWidth: 2, borderRadius: 4 },
            breadcrumb: {
              show: true,
              bottom: 0,
              left: 0,
              height: 22,
              itemStyle: {
                color: css('--muted-bg'),
                borderColor: card,
                textStyle: { color: text },
              },
              emphasis: { itemStyle: { color: css('--line') } },
            },
            emphasis: { itemStyle: { borderColor: muted } },
          },
        ],
      },
      true,
    );
  }

  $effect(() => {
    void tree;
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

{#if tree.children.length === 0}
  <p class="muted small">Pas de fichiers suivis connus pour ce dépôt.</p>
{:else}
  <p class="muted small legend">
    Surface : nombre de fichiers ({fileCount}). Couleur : fichiers modifiés par les commits des 30
    derniers jours. Toucher un dossier pour l'ouvrir.
  </p>
  <ul class="scale small" aria-label="Échelle des modifications">
    {#each legend as l (l.step)}
      <li><span class="sw" style:background="var(--seq-{l.step})"></span>{l.label}</li>
    {/each}
  </ul>
  <div class="chart" bind:this={el}></div>
  <details>
    <summary class="small">Voir en tableau ({top.length} plus gros dossiers)</summary>
    <table class="small">
      <thead><tr><th>Dossier</th><th>Fichiers</th><th>Modif. 30 j</th></tr></thead>
      <tbody>
        {#each top as d (d.path)}
          <tr>
            <td class="mono">{d.path ? d.path + '/' : '(racine)'}</td>
            <td>{d.files}</td>
            <td>{d.recent || 0}</td>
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
    height: 280px;
  }
  .legend {
    margin: 0 0 0.3rem;
  }
  .scale {
    display: flex;
    flex-wrap: wrap;
    gap: 0.2rem 0.8rem;
    list-style: none;
    margin: 0 0 0.4rem;
    padding: 0;
    color: var(--muted);
  }
  .sw {
    display: inline-block;
    width: 14px;
    height: 10px;
    border-radius: 3px;
    margin-right: 0.3rem;
    vertical-align: middle;
    box-shadow: inset 0 0 0 1px var(--line);
  }
  details {
    margin-top: 0.4rem;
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
    overflow-wrap: anywhere;
  }
</style>
