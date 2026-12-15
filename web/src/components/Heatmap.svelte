<script>
  import { heatLevel, WEEKDAYS } from '../lib/stats.js';

  /** @type {{ heatmap: number[][] }} lundi d'abord, 24 heures, messages */
  let { heatmap } = $props();

  const max = $derived(Math.max(0, ...heatmap.flat()));
  const total = $derived(heatmap.flat().reduce((a, b) => a + b, 0));
  const hours = Array.from({ length: 24 }, (_, h) => h);
  /** @param {number} n */
  const plural = (n) => `${n} message${n > 1 ? 's' : ''}`;
</script>

<div class="heat" role="img" aria-label="Messages de Claude par jour de la semaine et par heure">
  <span></span>
  {#each hours as h (h)}<span class="hour small">{h % 6 === 0 ? `${h} h` : ''}</span>{/each}
  {#each heatmap as row, d (d)}
    <span class="day small">{WEEKDAYS[d]}</span>
    {#each row as n, h (h)}
      <span class="cell l{heatLevel(n, max)}" title="{WEEKDAYS[d]} {h} h : {plural(n)}"></span>
    {/each}
  {/each}
</div>
<div class="scale small muted">
  <span>moins</span>
  {#each [0, 1, 2, 3, 4] as l (l)}<span class="cell l{l}"></span>{/each}
  <span>plus</span>
</div>
<p class="small muted max">Case la plus foncée : {plural(max)} dans l'heure.</p>
<details class="small">
  <summary>Voir en tableau</summary>
  <div class="scroll">
    <table>
      <thead>
        <tr>
          <th scope="col">Jour</th>
          <th scope="col">Heures les plus actives</th>
          <th scope="col" class="num">Messages</th>
        </tr>
      </thead>
      <tbody>
        {#each heatmap as row, d (d)}
          {@const sum = row.reduce((a, b) => a + b, 0)}
          <tr>
            <th scope="row">{WEEKDAYS[d]}</th>
            <td>
              {row
                .map((n, h) => ({ n, h }))
                .filter((x) => x.n > 0)
                .sort((a, b) => b.n - a.n)
                .slice(0, 3)
                .map((x) => `${x.h} h (${x.n})`)
                .join(', ') || '—'}
            </td>
            <td class="num">{sum}</td>
          </tr>
        {/each}
        <tr><th scope="row">Total</th><td></td><td class="num">{total}</td></tr>
      </tbody>
    </table>
  </div>
</details>

<style>
  .heat {
    display: grid;
    grid-template-columns: 2.2rem repeat(24, minmax(0, 1fr));
    gap: 2px;
    align-items: center;
  }
  .hour {
    color: var(--muted);
    font-size: 0.7rem;
    white-space: nowrap;
    overflow: visible;
  }
  .day {
    color: var(--muted);
    font-size: 0.75rem;
  }
  .cell {
    display: block;
    aspect-ratio: 1;
    min-height: 9px;
    border-radius: 2px;
  }
  /* Une seule teinte, du plus clair au plus foncé (fond de carte mélangé). */
  .l0 {
    background: var(--muted-bg);
  }
  .l1 {
    background: color-mix(in srgb, var(--series-1) 25%, var(--card));
  }
  .l2 {
    background: color-mix(in srgb, var(--series-1) 50%, var(--card));
  }
  .l3 {
    background: color-mix(in srgb, var(--series-1) 75%, var(--card));
  }
  .l4 {
    background: var(--series-1);
  }
  .scale {
    display: flex;
    align-items: center;
    gap: 3px;
    margin-top: 0.4rem;
  }
  .scale .cell {
    width: 10px;
    min-height: 10px;
  }
  .max {
    margin: 0.2rem 0 0;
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
  }
  thead th {
    color: var(--muted);
  }
  .num {
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
</style>
