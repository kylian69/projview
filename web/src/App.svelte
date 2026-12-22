<script>
  import { onMount } from 'svelte';
  import HistoryPage from './components/HistoryPage.svelte';
  import Home from './components/Home.svelte';
  import Login from './components/Login.svelte';
  import ProjectPage from './components/ProjectPage.svelte';
  import SessionPage from './components/SessionPage.svelte';
  import StatsPage from './components/StatsPage.svelte';
  import Settings from './components/Settings.svelte';
  import { logout } from './lib/api.js';
  import { connect, disconnect, live, refresh, refreshProjects } from './lib/live.svelte.js';
  import { parseHash, settingsHref, statsHref } from './lib/router.js';
  import { unlock, unlocked } from './lib/sounds.js';
  import { todoCount } from './lib/sessions.js';
  import { effectiveState } from './lib/format.js';
  import { closeStale, setBadge } from './lib/push.js';

  let route = $state(parseHash(location.hash));
  let now = $state(Date.now());
  const todo = $derived(todoCount(live.sessions, now));

  async function start() {
    await refresh();
    if (live.auth === 'ok') {
      refreshProjects();
      connect();
    }
  }

  async function signOut() {
    disconnect();
    await logout();
    live.auth = 'needed';
    live.sessions = [];
    live.projects = [];
    live.projectsLoaded = false;
    live.notifications = {};
    live.notificationsLoaded = false;
  }

  onMount(() => {
    const onHash = () => (route = parseHash(location.hash));
    window.addEventListener('hashchange', onHash);
    const tick = setInterval(() => (now = Date.now()), 15000);
    // Safari sur iPhone : le son n'est permis qu'après un premier appui
    // (touchend ou click selon les versions) ; on réessaie jusqu'à réussite.
    const gestures = ['touchend', 'click', 'keydown'];
    const onGesture = () => {
      unlock();
      if (unlocked()) for (const g of gestures) window.removeEventListener(g, onGesture);
    };
    for (const g of gestures) window.addEventListener(g, onGesture);
    start();
    return () => {
      window.removeEventListener('hashchange', onHash);
      clearInterval(tick);
      for (const g of gestures) window.removeEventListener(g, onGesture);
      disconnect();
    };
  });

  $effect(() => {
    document.title = todo > 0 ? `(${todo}) projview` : 'projview';
    // Badge de l'icône (application installée) : iOS ne peut pas le baisser
    // en arrière-plan, la page le recale dès qu'elle est ouverte (D42).
    if (live.auth === 'ok' && live.loaded) setBadge(todo);
  });

  // Notifications d'attentes réglées ailleurs : retirées à l'ouverture et au
  // retour au premier plan.
  $effect(() => {
    if (live.auth !== 'ok' || !live.loaded) return;
    const waiting = new Set(
      live.sessions.filter((s) => effectiveState(s, now) === 'waiting').map((s) => s.id),
    );
    const clean = () => document.visibilityState === 'visible' && closeStale(waiting);
    clean();
    document.addEventListener('visibilitychange', clean);
    return () => document.removeEventListener('visibilitychange', clean);
  });
</script>

<div class="page" class:wide={route.page === 'project'}>
  <nav>
    <a href="#/" class="brand">projview</a>
    {#if live.auth === 'ok'}
      <span
        class="status small"
        class:off={!live.connected}
        title={live.connected ? 'en direct' : 'reconnexion…'}
      >
        <span class="dot" aria-hidden="true">●</span><span class="label">
          {live.connected ? 'en direct' : 'reconnexion…'}
        </span>
      </span>
      <a class="nav-link" href={statsHref()} class:current={route.page === 'stats'}>Stats</a>
      <a class="nav-link" href="#/historique" class:current={route.page === 'history'}>
        Historique
      </a>
      <a class="gear" href={settingsHref} aria-label="Réglages" title="Réglages">⚙</a>
      <button
        class="link small logout"
        onclick={signOut}
        aria-label="Déconnexion"
        title="Déconnexion"
      >
        <span class="label">Déconnexion</span><span class="icon" aria-hidden="true">⏻</span>
      </button>
    {/if}
  </nav>

  {#if live.error}<p class="card error small">Erreur : {live.error}</p>{/if}
  {#if live.notice}<p class="card error small" role="status">{live.notice}</p>{/if}

  {#if live.auth === 'needed'}
    <Login onSuccess={start} />
  {:else if live.auth === 'unknown'}
    <p class="muted">Chargement…</p>
  {:else if route.page === 'session'}
    {#key route.id}
      <SessionPage id={route.id} {now} />
    {/key}
  {:else if route.page === 'stats'}
    <StatsPage query={route.query} />
  {:else if route.page === 'history'}
    {#key route.query}
      <HistoryPage query={route.query} />
    {/key}
  {:else if route.page === 'settings'}
    <Settings {now} />
  {:else if route.page === 'project'}
    {#key route.id}
      <ProjectPage id={route.id} {now} />
    {/key}
  {:else}
    <Home {now} />
  {/if}
</div>

<style>
  .page {
    max-width: 46rem;
    margin: 0 auto;
    padding: 0.75rem 0.85rem 3rem;
  }
  /* Page Projet : deux colonnes sur grand écran (phase 10, F5). */
  @media (min-width: 1100px) {
    .page.wide {
      max-width: 78rem;
    }
  }
  nav {
    display: flex;
    align-items: center;
    gap: 0.8rem;
    margin-bottom: 1rem;
  }
  .brand {
    font-weight: 800;
    font-size: 1.25rem;
    text-decoration: none;
    color: var(--text);
    margin-right: auto;
  }
  .status {
    color: var(--idle-fg);
  }
  .status .dot,
  .logout .icon {
    display: none;
  }
  /* Téléphone : l'état devient un point, la déconnexion une icône. */
  @media (max-width: 30rem) {
    nav {
      gap: 0.6rem;
    }
    .status .label,
    .logout .label {
      display: none;
    }
    .status .dot {
      display: inline;
    }
    .logout .icon {
      display: inline;
      font-size: 1.2rem;
    }
    .logout {
      min-width: 44px;
      min-height: 44px;
    }
  }
  @media (max-width: 22rem) {
    nav {
      gap: 0.35rem;
    }
    .brand {
      font-size: 1.05rem;
    }
    .gear,
    .logout {
      min-width: 36px;
    }
  }
  .status.off {
    color: var(--muted);
  }
  .nav-link {
    display: inline-flex;
    align-items: center;
    min-height: 44px;
    color: var(--link);
    text-decoration: none;
    font-weight: 600;
  }
  .nav-link.current {
    color: var(--text);
  }
  .gear {
    display: inline-grid;
    place-items: center;
    min-width: 44px;
    min-height: 44px;
    font-size: 1.3rem;
    text-decoration: none;
    color: var(--muted);
  }
  .link {
    background: none;
    border: 0;
    color: var(--link);
    padding: 0;
  }
  .error {
    color: var(--error-fg);
  }
</style>
