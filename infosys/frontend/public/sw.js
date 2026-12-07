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

// Verdant M3 Web Push Notification Handlers
self.addEventListener('push', (event) => {
	let data = {};
	try {
		data = event.data ? event.data.json() : {};
	} catch (e) {
		data = { title: 'Verdant Alert', body: event.data ? event.data.text() : 'Field alert received' };
	}
	const title = data.title || 'Verdant Field Alert';
	const options = {
		body: data.body || 'Tap to view alert details.',
		icon: data.icon || '/icon-192.png',
		badge: '/icon-192.png',
		tag: data.tag || 'verdant-alert',
		data: data.data || { url: '/alerts' },
		actions: [
			{ action: 'open', title: 'Open Alert' },
			{ action: 'ack', title: 'Acknowledge' }
		]
	};
	event.waitUntil(self.registration.showNotification(title, options));
});

self.addEventListener('notificationclick', (event) => {
	event.notification.close();
	const notifData = event.notification.data || {};
	let targetUrl = notifData.url || '/alerts';
	if (event.action === 'ack' && notifData.alert_id) {
		targetUrl = `/alerts?id=${encodeURIComponent(notifData.alert_id)}&ack=1`;
	}
	event.waitUntil(
		clients.matchAll({ type: 'window', includeUncontrolled: true }).then((windowClients) => {
			for (const client of windowClients) {
				if ('focus' in client) {
					client.navigate(targetUrl);
					return client.focus();
				}
			}
			if (clients.openWindow) {
				return clients.openWindow(targetUrl);
			}
		})
	);
});
