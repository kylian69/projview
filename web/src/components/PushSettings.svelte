<script>
  import { onMount } from 'svelte';
  import { prefs as soundPrefs } from '../lib/live.svelte.js';
  import { timeAgo } from '../lib/format.js';
  import {
    disablePush,
    enablePush,
    PUSH_KINDS,
    PUSH_LABELS,
    pushInfo,
    pushSupport,
    removeDevice,
    savedDevice,
    saveDevice,
    testDevice,
    updateDevice,
  } from '../lib/push.js';

  /** @type {any} */
  let info = $state(null);
  let error = $state('');
  let notice = $state('');
  let busy = $state(false);
  let myId = $state(savedDevice());
  const support = pushSupport();

  // Formulaire de l'appareil courant.
  let label = $state('');
  /** @type {Record<string, boolean>} */
  let kinds = $state({});
  let quietOn = $state(false);
  let quietFrom = $state('22:00');
  let quietTo = $state('07:30');
  let neutral = $state(false);

  const mine = $derived(info?.devices?.find((/** @type {any} */ d) => d.id === myId) ?? null);
  const others = $derived(info?.devices?.filter((/** @type {any} */ d) => d.id !== myId) ?? []);

  /** @param {any} d */
  function fill(d) {
    label = d.label;
    kinds = { ...d.prefs.kinds };
    quietOn = !!d.prefs.quiet_from;
    quietFrom = d.prefs.quiet_from || soundPrefs.quiet.start;
    quietTo = d.prefs.quiet_to || soundPrefs.quiet.end;
    neutral = d.prefs.neutral;
  }

  async function load() {
    try {
      info = await pushInfo();
      error = '';
      // Appareil retiré ailleurs (ou abonnement expiré) : on l'oublie ici.
      if (myId && !info.devices.some((/** @type {any} */ d) => d.id === myId)) {
        saveDevice(null);
        myId = null;
      }
      const d = info.devices.find((/** @type {any} */ d) => d.id === myId);
      if (d) fill(d);
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    }
  }

  onMount(load);

  /** @param {() => Promise<void>} fn */
  async function run(fn) {
    busy = true;
    error = '';
    notice = '';
    try {
      await fn();
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }

  function currentPrefs() {
    return {
      kinds,
      quiet_from: quietOn ? quietFrom : '',
      quiet_to: quietOn ? quietTo : '',
      neutral,
    };
  }

  const enable = () =>
    run(async () => {
      // Heures de silence des sons reprises par défaut.
      const q = soundPrefs.quiet;
      const initial = q.enabled ? { kinds: {}, quiet_from: q.start, quiet_to: q.end } : null;
      const d = await enablePush(info.public_key, initial);
      myId = d.id;
      await load();
      notice = 'Notifications activées sur cet appareil.';
    });

  const disable = () =>
    run(async () => {
      await disablePush(myId);
      myId = null;
      await load();
      notice = 'Notifications coupées sur cet appareil.';
    });

  const save = () =>
    run(async () => {
      if (myId === null) return;
      fill(await updateDevice(myId, label, currentPrefs()));
      await load();
      notice = 'Réglages enregistrés.';
    });

  /** @param {number} id */
  const test = (id) =>
    run(async () => {
      await testDevice(id);
      notice = 'Notification d’essai envoyée.';
    });

  /** @param {any} d */
  const remove = (d) =>
    run(async () => {
      if (!confirm(`Retirer « ${d.label} » ? Il ne recevra plus de notification.`)) return;
      await removeDevice(d.id);
      await load();
    });
</script>

<section class="card">
  <h3>Notifications</h3>
  <p class="muted small">
    Arrivent application fermée et téléphone verrouillé. Elles ne montrent ni commande, ni prompt,
    ni chemin : seulement le projet, l'agent (Claude Code ou Codex) et ce qui se passe. Autoriser
    une commande demande toujours le PIN, sur la page de la session.
  </p>

  {#if error}<p class="small err" role="alert">{error}</p>{/if}
  {#if notice}<p class="small ok" role="status">{notice}</p>{/if}

  {#if !info}
    {#if !error}<p class="muted small">Chargement…</p>{/if}
  {:else if !info.enabled}
    <p class="small warn">
      Non configurées sur le serveur (<code>PROJVIEW_VAPID_PRIVATE_KEY</code>).
    </p>
  {:else if support === 'install'}
    <p class="small warn">
      Sur iPhone, ajoute d'abord projview à l'écran d'accueil (bouton Partager, puis « Sur l'écran
      d'accueil »), et ouvre-le depuis son icône. Il faut iOS 16.4 ou plus.
    </p>
  {:else if support === 'unsupported'}
    <p class="small warn">Ce navigateur ne reçoit pas les notifications push.</p>
  {:else if !mine}
    <button type="button" class="primary" onclick={enable} disabled={busy}>
      Activer sur cet appareil
    </button>
  {:else}
    <label class="field">
      <span class="small">Nom de cet appareil</span>
      <input type="text" maxlength="64" bind:value={label} />
    </label>
    <ul class="kinds">
      {#each PUSH_KINDS as k (k)}
        <li>
          <label class="check">
            <input type="checkbox" bind:checked={kinds[k]} />
            <span>{PUSH_LABELS[k]}</span>
          </label>
        </li>
      {/each}
    </ul>
    <label class="check">
      <input type="checkbox" bind:checked={quietOn} />
      <span>Aucune notification entre</span>
    </label>
    <div class="row">
      <input type="time" aria-label="Début du silence" bind:value={quietFrom} disabled={!quietOn} />
      <span>et</span>
      <input type="time" aria-label="Fin du silence" bind:value={quietTo} disabled={!quietOn} />
    </div>
    <label class="check">
      <input type="checkbox" bind:checked={neutral} />
      <span>
        Texte neutre
        <span class="muted small">« projview : une action attend », sans projet ni agent.</span>
      </span>
    </label>
    <div class="row">
      <button type="button" class="primary" onclick={save} disabled={busy}>Enregistrer</button>
      <button type="button" onclick={() => myId !== null && test(myId)} disabled={busy}>
        Notification d'essai
      </button>
      <button type="button" onclick={disable} disabled={busy}>Couper sur cet appareil</button>
    </div>
  {/if}

  {#if others.length > 0}
    <h4>Autres appareils</h4>
    <ul class="devices">
      {#each others as d (d.id)}
        <li>
          <span>
            <strong>{d.label}</strong>
            <span class="muted small">
              {d.host}{#if d.last_ok_at}
                · dernier envoi {timeAgo(d.last_ok_at, Date.now())}{/if}
            </span>
            {#if d.last_error}<span class="small err">{d.last_error}</span>{/if}
          </span>
          <span class="row">
            <button type="button" onclick={() => test(d.id)} disabled={busy}>Essai</button>
            <button type="button" onclick={() => remove(d)} disabled={busy}>Retirer</button>
          </span>
        </li>
      {/each}
    </ul>
  {/if}
</section>

<style>
  section {
    display: grid;
    gap: 0.7rem;
    margin-bottom: 1rem;
  }
  h3,
  h4,
  p {
    margin: 0;
  }
  .kinds,
  .devices {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    gap: 0.2rem;
  }
  .devices li {
    display: flex;
    justify-content: space-between;
    gap: 0.6rem;
    align-items: center;
    flex-wrap: wrap;
    padding: 0.4rem 0;
    border-top: 1px solid var(--line);
  }
  .devices li > span:first-child {
    display: grid;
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
  .field {
    display: grid;
    gap: 0.3rem;
  }
  button,
  input[type='time'],
  input[type='text'] {
    min-height: 44px;
    font: inherit;
  }
  .primary {
    font-weight: 600;
  }
  .warn {
    color: var(--waiting-fg);
  }
  .err {
    color: var(--error-fg);
  }
  .ok {
    color: var(--idle-fg);
  }
</style>
