<script>
  import { login } from '../lib/api.js';

  /** @type {{ onSuccess: () => void }} */
  let { onSuccess } = $props();
  let token = $state('');
  let error = $state('');
  let busy = $state(false);

  /** @param {SubmitEvent} e */
  async function submit(e) {
    e.preventDefault();
    busy = true;
    error = '';
    try {
      if (await login(token.trim())) {
        token = '';
        onSuccess();
      } else {
        error = 'Jeton refusé.';
      }
    } catch {
      error = 'Serveur injoignable.';
    } finally {
      busy = false;
    }
  }
</script>

<form class="card" onsubmit={submit}>
  <h2>Connexion</h2>
  <p class="muted small">
    Colle le jeton de lecture (Vault : <code>secret/projview/server</code>, clé
    <code>read_token</code>). Il n'est demandé qu'une fois par navigateur.
  </p>
  <label>
    Jeton de lecture
    <input type="password" autocomplete="current-password" bind:value={token} required />
  </label>
  {#if error}<p class="error">{error}</p>{/if}
  <button type="submit" disabled={busy || !token.trim()}>Se connecter</button>
</form>

<style>
  form {
    display: grid;
    gap: 0.75rem;
  }
  h2 {
    margin: 0;
  }
  label {
    display: grid;
    gap: 0.3rem;
    font-weight: 600;
  }
  input {
    font: inherit;
    padding: 0.6rem;
    border-radius: 8px;
    border: 1px solid var(--line);
    background: var(--bg);
    color: var(--text);
  }
  button {
    padding: 0.65rem;
    border-radius: 8px;
    border: 0;
    background: var(--link);
    color: white;
    font-weight: 650;
  }
  button:disabled {
    opacity: 0.5;
  }
  .error {
    color: var(--error-fg);
    margin: 0;
  }
</style>
