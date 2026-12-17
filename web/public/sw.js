// Service worker de projview (phase 10, D42) : notifications Web Push seulement.
// Aucun cache, aucun mode hors ligne : la page est toujours chargée du serveur.
//
// Le serveur envoie une charge au format « Declarative Web Push » de WebKit :
//   { "web_push": 8030, "notification": { title, body, navigate, tag, lang, app_badge, data } }
// Safari (iOS 18.4 et plus) sait l'afficher seul ; avec ce service worker, il
// nous la passe d'abord et nous l'affichons nous-mêmes (avec son « tag », pour
// remplacer la précédente de la même session). Chrome et Firefox ne
// connaissent que ce chemin.

self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', (event) => event.waitUntil(self.clients.claim()));

/** @param {PushEvent} event */
function readPayload(event) {
  try {
    const msg = event.data ? event.data.json() : null;
    if (msg && typeof msg === 'object' && msg.notification) return msg.notification;
  } catch {
    // charge illisible : notification neutre ci-dessous
  }
  return null;
}

self.addEventListener('push', (event) => {
  const n = readPayload(event) ?? {};
  const title = typeof n.title === 'string' && n.title ? n.title : 'projview';
  const navigate = typeof n.navigate === 'string' ? n.navigate : '/#/';
  const badge = Number(n.app_badge);
  const jobs = [
    self.registration.showNotification(title, {
      body: typeof n.body === 'string' ? n.body : 'Une action attend',
      tag: typeof n.tag === 'string' && n.tag ? n.tag : undefined,
      lang: 'fr',
      icon: '/icons/icon-192.png',
      badge: '/icons/icon-192.png',
      data: { navigate, ...(n.data && typeof n.data === 'object' ? n.data : {}) },
    }),
  ];
  if (Number.isFinite(badge) && 'setAppBadge' in self.navigator) {
    jobs.push(
      (badge > 0 ? self.navigator.setAppBadge(badge) : self.navigator.clearAppBadge()).catch(
        () => {},
      ),
    );
  }
  event.waitUntil(Promise.all(jobs));
});

self.addEventListener('notificationclick', (event) => {
  event.notification.close();
  const target = new URL(event.notification.data?.navigate ?? '/#/', self.location.origin);
  // Seulement vers projview lui-même.
  const url = target.origin === self.location.origin ? target.href : self.location.origin + '/#/';
  event.waitUntil(
    (async () => {
      const wins = await self.clients.matchAll({ type: 'window', includeUncontrolled: true });
      for (const w of wins) {
        if (new URL(w.url).origin !== self.location.origin) continue;
        await w.focus();
        // La page suit le fragment (#/session/…) : naviguer suffit.
        if ('navigate' in w) await w.navigate(url).catch(() => {});
        return;
      }
      await self.clients.openWindow(url);
    })(),
  );
});
