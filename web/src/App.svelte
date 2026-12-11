<script>
  import { onMount } from 'svelte';
  import { checkHealth } from './lib/health.js';

  let health = $state({ ok: false, label: 'Vérification…', version: undefined });

  onMount(async () => {
    health = await checkHealth();
  });
</script>

<main>
  <h1>projview</h1>
  <p>Interface en construction (phase 0).</p>
  <p class="status" class:ok={health.ok}>
    {health.label}{#if health.version}&nbsp;· version {health.version}{/if}
  </p>
</main>

<style>
  main {
    font-family: system-ui, sans-serif;
    max-width: 40rem;
    margin: 2rem auto;
    padding: 0 1rem;
  }
  .status {
    font-weight: 600;
    color: #b42318;
  }
  .status.ok {
    color: #067647;
  }
</style>
