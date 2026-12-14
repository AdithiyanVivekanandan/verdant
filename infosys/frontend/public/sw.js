// Only public, account-independent files belong in Cache Storage.
const CACHE_PREFIX = 'verdant-shell-';
const CACHE_NAME = CACHE_PREFIX + 'v5';
const OFFLINE_URL = '/offline.html';
const PUBLIC_ASSETS = [
	OFFLINE_URL,
	'/manifest.webmanifest',
	'/favicon.svg',
	'/apple-touch-icon.png',
	'/icon-192.png',
	'/icon-512.png',
];

self.addEventListener('install', (event) => {
	event.waitUntil((async () => {
		const cache = await caches.open(CACHE_NAME);
		await cache.addAll(PUBLIC_ASSETS.map((url) => new Request(url, {
			credentials: 'omit', cache: 'reload', redirect: 'error',
		})));
		await self.skipWaiting();
	})());
});

self.addEventListener('activate', (event) => {
	event.waitUntil((async () => {
		const names = await caches.keys();
		await Promise.all(names.filter((name) =>
			name.startsWith(CACHE_PREFIX) && name !== CACHE_NAME
		).map((name) => caches.delete(name)));
		await self.clients.claim();
	})());
});

self.addEventListener('fetch', (event) => {
	const request = event.request;
	if (request.method !== 'GET' || request.headers.has('authorization') ||
		request.headers.has('rsc') || request.headers.has('range')) return;

	const url = new URL(request.url);
	if (url.origin !== self.location.origin || url.pathname.startsWith('/api/')) return;

	if (request.mode === 'navigate') {
		event.respondWith(fetch(request).catch(async () => {
			const cache = await caches.open(CACHE_NAME);
			return await cache.match(OFFLINE_URL) || Response.error();
		}));
		return;
	}

	const isPublic = PUBLIC_ASSETS.includes(url.pathname);
	const isBuildAsset = url.pathname.startsWith('/_next/static/');
	if (url.search || (!isPublic && !isBuildAsset)) return;
	event.respondWith((async () => {
		const cache = await caches.open(CACHE_NAME);
		const cached = await cache.match(request);
		if (cached) return cached;
		const response = await fetch(new Request(request, { credentials: 'omit' }));
		const control = response.headers.get('cache-control') || '';
		if (response.ok && !response.redirected && response.status === 200 &&
			!/(?:private|no-store)/i.test(control) &&
			(isPublic || /(?:^|,\s*)immutable(?:,|$)/i.test(control))) {
			await cache.put(request, response.clone()).catch(() => {});
		}
		return response;
	})());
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
		icon: '/icon-192.png',
		badge: '/icon-192.png',
		tag: data.tag || 'verdant-alert',
		data: data.data || { url: '/alerts' },
		actions: [
			{ action: 'open', title: 'Open Alert' }
		]
	};
	event.waitUntil(self.registration.showNotification(title, options));
});

self.addEventListener('notificationclick', (event) => {
	event.notification.close();
	const notifData = event.notification.data || {};
	const alertsUrl = new URL('/alerts', self.location.origin);
	let targetUrl = alertsUrl;
	try {
		const url = new URL(notifData.url || '/alerts', self.location.origin);
		if (url.origin === alertsUrl.origin && url.pathname === alertsUrl.pathname) targetUrl = url;
	} catch {
		// Malformed targets open the alert centre.
	}
	if (notifData.alert_id) targetUrl.searchParams.set('id', String(notifData.alert_id));

	event.waitUntil((async () => {
		for (const client of await self.clients.matchAll({ type: 'window', includeUncontrolled: true })) {
			const navigated = await client.navigate(targetUrl.href).catch(() => null);
			if (navigated) return navigated.focus();
		}
		return self.clients.openWindow(targetUrl.href);
	})());
});
