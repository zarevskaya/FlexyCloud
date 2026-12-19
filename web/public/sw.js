// Service Worker PWA minimal et sûr :
// Ne met JAMAIS en cache /api/, /dav/ ni /s/ (données privées / flux temps réel).
const CACHE_NAME = 'cloud-pwa-v1';
const STATIC_ASSETS = ['/icon.svg', '/icon-192.png', '/icon-512.png'];

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches
      .open(CACHE_NAME)
      .then((cache) => cache.addAll(STATIC_ASSETS))
      .catch(() => {}),
  );
  self.skipWaiting();
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) => Promise.all(keys.filter((k) => k !== CACHE_NAME).map((k) => caches.delete(k))))
      .then(() => self.clients.claim()),
  );
});

self.addEventListener('fetch', (event) => {
  const req = event.request;
  if (req.method !== 'GET') return;

  const url = new URL(req.url);
  if (url.origin !== self.location.origin) return;
  if (
    url.pathname.startsWith('/api/') ||
    url.pathname === '/dav' ||
    url.pathname.startsWith('/dav/') ||
    url.pathname.startsWith('/s/')
  ) {
    return;
  }

  // Navigation HTML : réseau d'abord, page hors-ligne propre si pas de réseau
  if (req.mode === 'navigate') {
    event.respondWith(
      fetch(req).catch(
        () =>
          new Response(
            '<!doctype html><html lang="fr"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>FlexyCloud — Hors ligne</title><style>body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:#020617;color:#e2e8f0;font-family:system-ui,sans-serif;text-align:center;padding:24px}main{max-width:360px;background:#0f172a;border:1px solid #1e293b;border-radius:16px;padding:28px}h1{font-size:18px;margin:0 0 8px}p{font-size:13px;color:#94a3b8;margin:0 0 18px}button{background:#38bdf8;color:#020617;border:0;border-radius:10px;padding:10px 18px;font-weight:600;cursor:pointer}</style></head><body><main><h1>Connexion interrompue</h1><p>Votre serveur FlexyCloud est temporairement injoignable. Vérifiez votre réseau puis réessayez.</p><button onclick="location.reload()">Réessayer</button></main></body></html>',
            { status: 503, headers: { 'Content-Type': 'text/html; charset=utf-8' } },
          ),
      ),
    );
    return;
  }

  // Icônes PWA : cache d'abord avec fallback réseau
  if (STATIC_ASSETS.includes(url.pathname)) {
    event.respondWith(
      caches.match(req).then((cached) => cached || fetch(req)),
    );
  }
});
