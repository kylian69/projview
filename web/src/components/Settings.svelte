<script>
  import { live, prefs, savePrefs } from '../lib/live.svelte.js';
  import { inQuiet, KIND_LABELS, KINDS, SOUND_NAMES } from '../lib/settings.js';
  import { play, unlocked } from '../lib/sounds.js';
  import PushSettings from './PushSettings.svelte';

  /** @type {{ now: number }} */
  let { now } = $props();
  let ready = $state(unlocked());

  // Toute modification est gardée dans le navigateur.
  $effect(() => {
    JSON.stringify(prefs);
    savePrefs();
  });

  /** @type {Record<string, string>} */
  const hints = {
    turn: 'Claude a fini de répondre (Stop).',
    wait: 'Permission, question ou saisie attendue.',
    context: '',
  };
  const contextHint = $derived(
    live.contextAlert > 0
      ? `Le contexte d'une session dépasse ${live.contextAlert} % (seuil du serveur).`
      : 'Seuil désactivé sur le serveur (PROJVIEW_CONTEXT_ALERT) : ce son ne jouera pas.',
  );
  const quietNow = $derived(inQuiet(new Date(now), prefs.quiet));

  /** @param {string} sound */
  function test(sound) {
    // Jouer dans le geste débloque aussi le son pour la suite.
    play(sound, prefs.volume);
    setTimeout(() => (ready = unlocked()), 300);
  }
</script>

<nav class="crumbs"><a class="back" href="#/">← Accueil</a></nav>
<h2>Réglages</h2>

<PushSettings />

<section class="card">
  <h3>Sons</h3>
  <p class="muted small">
    Joués par cette page quand une session change d'état. Réglages propres à ce navigateur.
  </p>
  {#if !ready}
    <p class="small warn">
      Touche « Essayer » une fois : Safari sur iPhone ne joue aucun son avant un premier appui sur
      la page.
    </p>
  {/if}

  <ul class="kinds">
    {#each KINDS as k (k)}
      {@const off = k === 'context' && live.contextAlert <= 0}
      <li>
        <label class="check">
          <input type="checkbox" bind:checked={prefs.kinds[k].enabled} disabled={off} />
          <span>
            <strong>{KIND_LABELS[k]}</strong>
            <span class="muted small">{k === 'context' ? contextHint : hints[k]}</span>
          </span>
        </label>
        <div class="row">
          <select
            bind:value={prefs.kinds[k].sound}
            aria-label="Son : {KIND_LABELS[k]}"
            disabled={off || !prefs.kinds[k].enabled}
          >
            {#each SOUND_NAMES as n (n)}
              <option value={n}>{n}</option>
            {/each}
          </select>
          <button type="button" onclick={() => test(prefs.kinds[k].sound)}>Essayer</button>
        </div>
      </li>
    {/each}
  </ul>

  <label class="volume">
    <span>Volume <span class="muted small">{prefs.volume} %</span></span>
    <input type="range" min="0" max="100" step="5" bind:value={prefs.volume} />
  </label>
</section>

<section class="card">
  <h3>Heures de silence</h3>
  <label class="check">
    <input type="checkbox" bind:checked={prefs.quiet.enabled} />
    <span>Aucun son entre</span>
  </label>
  <div class="row">
    <input
      type="time"
      aria-label="Début du silence"
      bind:value={prefs.quiet.start}
      disabled={!prefs.quiet.enabled}
    />
    <span>et</span>
    <input
      type="time"
      aria-label="Fin du silence"
      bind:value={prefs.quiet.end}
      disabled={!prefs.quiet.enabled}
    />
  </div>
  {#if quietNow}<p class="small muted">Silence en cours.</p>{/if}
</section>

<section class="card">
  <h3>Sessions concernées</h3>
  <label class="check">
    <input type="radio" name="scope" value="all" bind:group={prefs.scope} />
    <span>Toutes les sessions</span>
  </label>
  <label class="check">
    <input type="radio" name="scope" value="pinned" bind:group={prefs.scope} />
    <span>Les sessions épinglées seulement</span>
  </label>
</section>

<section class="card">
  <h3>Reprise automatique</h3>
  <p class="small">
    Quand une session s'arrête sur une limite d'usage, projview la relance seule à la levée de la
    limite (trois fois de suite au plus). Chaque reprise prévue s'annule depuis la session. Pour la
    couper sur une machine : <code>PROJVIEW_AUTORESUME=0</code> dans
    <code>~/.config/projview/env</code>.
  </p>
</section>

<p class="muted small">
  Aucun son ne joue page fermée ou téléphone verrouillé : les notifications ci-dessus et les alertes
  Discord prennent le relais.
</p>

<style>
  section {
    display: grid;
    gap: 0.7rem;
    margin-bottom: 1rem;
  }
  h3 {
    margin: 0;
  }
  p {
    margin: 0;
  }
  .kinds {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    gap: 0.9rem;
  }
  .kinds li {
    display: grid;
    gap: 0.4rem;
  }
  .check {
    display: flex;
    gap: 0.6rem;
    align-items: flex-start;
    min-height: 44px;
  }
  .check input {
    width: 1.2rem;
    height: 1.2rem;
    margin-top: 0.15rem;
    flex: none;
  }
  .check span {
    display: grid;
    gap: 0.1rem;
  }
  .row {
    display: flex;
    gap: 0.6rem;
    align-items: center;
    flex-wrap: wrap;
  }
  select,
  button,
  input[type='time'] {
    min-height: 44px;
    font: inherit;
  }
  .volume {
    display: grid;
    gap: 0.3rem;
  }
  .volume input {
    width: 100%;
  }
  .warn {
    color: var(--waiting-fg);
  }
</style>
