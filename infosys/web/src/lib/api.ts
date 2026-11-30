import { browser } from '$app/environment';
import { writable } from 'svelte/store';

const API_BASE = typeof window !== 'undefined'
	? (window as any).__VERDANT_API_URL__ || ''
	: 'http://127.0.0.1:8004';

const TOKEN_STORAGE_KEY = 'verdant_token';
const USER_STORAGE_KEY = 'verdant_user';
const CACHE_PREFIX = 'verdant_cache_v1:';

let memoryToken: string | null = null;

export interface OfflineCacheState {
	isOffline: boolean;
	usingCached: boolean;
	cachedAt: string | null;
	lastError: string | null;
}

export const offlineCacheStatus = writable<OfflineCacheState>({
	isOffline: false,
	usingCached: false,
	cachedAt: null,
	lastError: null
});

const cachedPayloadMeta = new WeakMap<object, { cachedAt: string; path: string }>();

export function getCachedMeta(data: unknown): { cachedAt: string; path: string } | null {
	if (data && typeof data === 'object') {
		return cachedPayloadMeta.get(data as object) ?? null;
	}
	return null;
}

export class ApiError extends Error {
	status: number;
	code?: string;
	requestId?: string;
	details?: unknown;

	constructor(status: number, message: string, opts?: { code?: string; requestId?: string; details?: unknown }) {
		super(message);
		this.name = 'ApiError';
		this.status = status;
		this.code = opts?.code;
		this.requestId = opts?.requestId;
		this.details = opts?.details;
	}
}

export function setAuthToken(newToken: string | null) {
	memoryToken = newToken;
	if (browser) {
		if (newToken) {
			localStorage.setItem(TOKEN_STORAGE_KEY, newToken);
		} else {
			localStorage.removeItem(TOKEN_STORAGE_KEY);
			localStorage.removeItem(USER_STORAGE_KEY);
		}
	}
}

export function getAuthToken(): string | null {
	if (!memoryToken && browser) {
		memoryToken = localStorage.getItem(TOKEN_STORAGE_KEY);
	}
	return memoryToken;
}

export function clearAuthSession() {
	setAuthToken(null);
}

export function createRequestId(): string {
	if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
		return crypto.randomUUID();
	}
	return `req-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
}

function buildErrorMessage(status: number, payload: any, fallback: string): string {
	if (payload && typeof payload === 'object') {
		if (typeof payload.detail === 'string' && payload.detail.trim()) return payload.detail;
		if (typeof payload.error === 'string' && payload.error.trim()) return payload.error;
		if (typeof payload.message === 'string' && payload.message.trim()) return payload.message;
	}
	return fallback || `Request failed with status ${status}`;
}

export interface RequestOptions extends RequestInit {
	timeoutMs?: number;
	skipAuth?: boolean;
	allowCacheFallback?: boolean;
	retries?: number;
}

function cacheStorageKey(path: string): string {
	const token = getAuthToken();
	const tag = token ? token.slice(-10) : 'anon';
	return `${CACHE_PREFIX}${tag}:${path}`;
}

function saveCachedGet(path: string, payload: unknown) {
	if (!browser || path.startsWith('/api/v1/auth/')) return;
	try {
		const record = {
			savedAt: new Date().toISOString(),
			data: payload
		};
		localStorage.setItem(cacheStorageKey(path), JSON.stringify(record));
	} catch {
		// Ignore quota errors cleanly.
	}
}

function readCachedGet<T>(path: string): { data: T; savedAt: string } | null {
	if (!browser || path.startsWith('/api/v1/auth/')) return null;
	try {
		const raw = localStorage.getItem(cacheStorageKey(path));
		if (!raw) return null;
		const parsed = JSON.parse(raw);
		if (!parsed || typeof parsed !== 'object' || parsed.data === undefined) return null;
		return { data: parsed.data as T, savedAt: String(parsed.savedAt || '') };
	} catch {
		return null;
	}
}

function delayMs(ms: number) {
	return new Promise((resolve) => setTimeout(resolve, ms));
}

function isRetryable(err: unknown): boolean {
	if (!(err instanceof ApiError)) return true;
	if (err.code === 'ABORTED') return false;
	return err.status === 0 || err.status === 502 || err.status === 503 || err.status === 504;
}

async function singleFetch<T = any>(path: string, options: RequestOptions = {}): Promise<T> {
	const requestId = createRequestId();
	const headers = new Headers(options.headers || {});
	if (!headers.has('Content-Type') && options.body !== undefined && !(typeof FormData !== 'undefined' && options.body instanceof FormData)) {
		headers.set('Content-Type', 'application/json');
	}
	headers.set('X-Request-ID', requestId);

	if (!options.skipAuth) {
		const authToken = getAuthToken();
		if (authToken) {
			headers.set('Authorization', `Bearer ${authToken}`);
		}
	}

	const controller = new AbortController();
	const externalSignal = options.signal;
	if (externalSignal) {
		if (externalSignal.aborted) {
			controller.abort(externalSignal.reason);
		} else {
			externalSignal.addEventListener('abort', () => controller.abort(externalSignal.reason), { once: true });
		}
	}

	const timeoutMs = options.timeoutMs ?? 20000;
	const timer =
		timeoutMs > 0
			? setTimeout(() => controller.abort(new DOMException('Request timed out', 'TimeoutError')), timeoutMs)
			: null;

	try {
		const res = await fetch(`${API_BASE}${path}`, {
			...options,
			credentials: options.credentials ?? 'omit',
			headers,
			signal: controller.signal
		});

		const responseRequestId = res.headers.get('X-Request-ID') || requestId;
		const contentType = res.headers.get('content-type') || '';

		let payload: any = null;
		if (res.status !== 204) {
			if (contentType.includes('application/json')) {
				payload = await res.json().catch(() => null);
			} else {
				const text = await res.text().catch(() => '');
				payload = text ? { message: text } : null;
			}
		}

		if (!res.ok) {
			if (res.status === 401 && browser && !options.skipAuth) {
				const currentToken = getAuthToken();
				if (currentToken) {
					clearAuthSession();
				}
			}
			throw new ApiError(res.status, buildErrorMessage(res.status, payload, res.statusText), {
				code: payload?.code,
				requestId: responseRequestId,
				details: payload
			});
		}

		return (payload ?? ({} as T)) as T;
	} catch (err: any) {
		if (err instanceof ApiError) {
			throw err;
		}
		if (err?.name === 'AbortError' || err?.name === 'TimeoutError') {
			const isTimeout = err?.name === 'TimeoutError' || err?.message?.includes('timed out');
			throw new ApiError(isTimeout ? 504 : 0, isTimeout ? 'The server took too long to respond.' : 'Request cancelled.', {
				code: isTimeout ? 'TIMEOUT' : 'ABORTED',
				requestId
			});
		}
		throw new ApiError(0, err?.message || 'Unable to reach the Verdant backend service.', {
			code: 'NETWORK_ERROR',
			requestId
		});
	} finally {
		if (timer) clearTimeout(timer);
	}
}

async function rawRequest<T = any>(path: string, options: RequestOptions = {}): Promise<T> {
	const method = (options.method || 'GET').toUpperCase();
	const isGet = method === 'GET';
	const maxRetries = options.retries ?? (isGet ? 2 : 0);

	let lastErr: unknown;
	for (let attempt = 0; attempt <= maxRetries; attempt++) {
		try {
			const data = await singleFetch<T>(path, options);
			if (isGet) {
				saveCachedGet(path, data);
				offlineCacheStatus.set({
					isOffline: false,
					usingCached: false,
					cachedAt: null,
					lastError: null
				});
			}
			return data;
		} catch (err) {
			lastErr = err;
			if (!isRetryable(err) || attempt === maxRetries || options.signal?.aborted) {
				break;
			}
			await delayMs(300 * (attempt + 1));
		}
	}

	if (isGet && options.allowCacheFallback !== false && isRetryable(lastErr)) {
		const cached = readCachedGet<T>(path);
		if (cached && cached.data !== undefined) {
			if (cached.data && typeof cached.data === 'object') {
				cachedPayloadMeta.set(cached.data as unknown as object, {
					cachedAt: cached.savedAt,
					path
				});
			}
			offlineCacheStatus.set({
				isOffline: typeof navigator !== 'undefined' ? !navigator.onLine : true,
				usingCached: true,
				cachedAt: cached.savedAt || null,
				lastError: lastErr instanceof Error ? lastErr.message : 'Network unavailable'
			});
			return cached.data;
		}
		offlineCacheStatus.update((prev) => ({
			...prev,
			isOffline: typeof navigator !== 'undefined' ? !navigator.onLine : true,
			lastError: lastErr instanceof Error ? lastErr.message : 'Network unavailable'
		}));
	}

	throw lastErr;
}

export const api = {
	get: <T = any>(path: string, opts?: RequestOptions) => rawRequest<T>(path, { ...opts, method: 'GET' }),
	post: <T = any>(path: string, body?: any, opts?: RequestOptions) =>
		rawRequest<T>(path, { ...opts, method: 'POST', body: body !== undefined ? JSON.stringify(body) : undefined }),
	postForm: <T = any>(path: string, formData: FormData, opts?: RequestOptions) =>
		rawRequest<T>(path, { ...opts, method: 'POST', body: formData }),
	put: <T = any>(path: string, body?: any, opts?: RequestOptions) =>
		rawRequest<T>(path, { ...opts, method: 'PUT', body: body !== undefined ? JSON.stringify(body) : undefined }),
	patch: <T = any>(path: string, body?: any, opts?: RequestOptions) =>
		rawRequest<T>(path, { ...opts, method: 'PATCH', body: body !== undefined ? JSON.stringify(body) : undefined }),
	del: <T = any>(path: string, opts?: RequestOptions) => rawRequest<T>(path, { ...opts, method: 'DELETE' })
};
