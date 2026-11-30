// Verdant Offline-First Service Worker (Phase 6B PWA)
const CACHE_NAME = 'verdant-shell-v2';
const PRECACHE_URLS = [
	'/',
	'/fields',
	'/guidance',
	'/weather',
	'/readings',
	'/reports',
	'/chat',
	'/offline',
	'/manifest.webmanifest',
	'/favicon.svg',
	'/icon-192.png',
	'/icon-512.png'
];

self.addEventListener('install', (event) => {
	event.waitUntil(
		caches
			.open(CACHE_NAME)
			.then((cache) => cache.addAll(PRECACHE_URLS).catch(() => {}))
			.then(() => self.skipWaiting())
	);
});

self.addEventListener('activate', (event) => {
	event.waitUntil(
		caches
			.keys()
			.then((keys) =>
				Promise.all(keys.filter((k) => k !== CACHE_NAME).map((k) => caches.delete(k)))
			)
			.then(() => self.clients.claim())
	);
});

self.addEventListener('fetch', (event) => {
	const req = event.request;
	if (req.method !== 'GET') return;

	const url = new URL(req.url);
	if (url.origin !== self.location.origin) return;

	// Never cache auth or vision photo payloads in SW HTTP cache
	if (url.pathname.startsWith('/api/v1/auth') || url.pathname.startsWith('/api/v1/vision')) {
		return;
	}

	// API GETs: Network-first with cached fallback for rural offline resilience
	if (url.pathname.startsWith('/api/')) {
		event.respondWith(
			fetch(req)
				.then((res) => {
					if (res.ok) {
						const copy = res.clone();
						caches.open(CACHE_NAME).then((cache) => cache.put(req, copy)).catch(() => {});
					}
					return res;
				})
				.catch(() => caches.match(req))
		);
		return;
	}

	// Page navigations: Network-first, fallback to cached route or /offline shell
	if (req.mode === 'navigate') {
		event.respondWith(
			fetch(req)
				.then((res) => {
					if (res.ok) {
						const copy = res.clone();
						caches.open(CACHE_NAME).then((cache) => cache.put(req, copy)).catch(() => {});
					}
					return res;
				})
				.catch(async () => (await caches.match(req)) || (await caches.match('/offline')) || (await caches.match('/')))
		);
		return;
	}

	// Static JS/CSS/WASM/Icons: Stale-While-Revalidate
	event.respondWith(
		caches.match(req).then((cached) => {
			const net = fetch(req)
				.then((res) => {
					if (res.ok) {
						const copy = res.clone();
						caches.open(CACHE_NAME).then((cache) => cache.put(req, copy)).catch(() => {});
					}
					return res;
				})
				.catch(() => cached);
			return cached || net;
		})
	);
});
