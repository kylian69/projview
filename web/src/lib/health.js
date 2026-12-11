/**
 * Interroge /api/health et renvoie un état lisible.
 * @param {typeof fetch} [fetcher]
 * @returns {Promise<{ ok: boolean, label: string, version?: string }>}
 */
export async function checkHealth(fetcher = fetch) {
  try {
    const res = await fetcher('/api/health');
    const body = await res.json();
    if (res.ok && body.status === 'ok') {
      return { ok: true, label: 'Serveur joignable', version: body.version };
    }
    return { ok: false, label: `Serveur en erreur (base : ${body.db ?? 'inconnue'})` };
  } catch {
    return { ok: false, label: 'Serveur injoignable' };
  }
}
