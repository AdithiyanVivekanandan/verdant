/**
 * Verdant Offline IndexedDB Queue (`verdant-idb`) & Auto-Sync Engine.
 * Safely stores farmer soil checks, watering deliveries, and draft chat questions
 * while offline on rural mobile connections, and replays them idempotently on reconnect.
 */
import { writable } from 'svelte/store';
import { browser } from '$app/environment';
import { api } from '$lib/api';

const DB_NAME = 'verdant-idb';
const DB_VERSION = 1;
const STORE_NAME = 'pending_mutations';

export interface OfflineMutation {
	id?: number;
	kind: 'soil_reading' | 'watering_event' | 'chat_draft';
	endpoint: string;
	method: 'POST' | 'PUT' | 'PATCH';
	payload: Record<string, unknown>;
	idempotencyKey: string;
	createdAt: string;
}

export const pendingOfflineCount = writable<number>(0);

function openDB(): Promise<IDBDatabase> {
	return new Promise((resolve, reject) => {
		if (!browser || typeof indexedDB === 'undefined') {
			reject(new Error('IndexedDB unavailable'));
			return;
		}
		const req = indexedDB.open(DB_NAME, DB_VERSION);
		req.onupgradeneeded = () => {
			const db = req.result;
			if (!db.objectStoreNames.contains(STORE_NAME)) {
				db.createObjectStore(STORE_NAME, { keyPath: 'id', autoIncrement: true });
			}
		};
		req.onsuccess = () => resolve(req.result);
		req.onerror = () => reject(req.error);
	});
}

export async function refreshPendingCount(): Promise<number> {
	try {
		const db = await openDB();
		const tx = db.transaction(STORE_NAME, 'readonly');
		const req = tx.objectStore(STORE_NAME).count();
		const count = await new Promise<number>((res, rej) => {
			req.onsuccess = () => res(req.result || 0);
			req.onerror = () => rej(req.error);
		});
		pendingOfflineCount.set(count);
		return count;
	} catch {
		return 0;
	}
}

export async function queueOfflineMutation(item: Omit<OfflineMutation, 'id' | 'createdAt' | 'idempotencyKey'> & { idempotencyKey?: string }): Promise<void> {
	const db = await openDB();
	const tx = db.transaction(STORE_NAME, 'readwrite');
	const record: OfflineMutation = {
		...item,
		idempotencyKey: item.idempotencyKey || `offline-${Date.now()}-${Math.random().toString(36).slice(2, 9)}`,
		createdAt: new Date().toISOString()
	};
	await new Promise<void>((res, rej) => {
		const req = tx.objectStore(STORE_NAME).add(record);
		req.onsuccess = () => res();
		req.onerror = () => rej(req.error);
	});
	await refreshPendingCount();
}

export async function flushOfflineMutations(): Promise<{ synced: number; remaining: number }> {
	if (!browser || (typeof navigator !== 'undefined' && !navigator.onLine)) {
		return { synced: 0, remaining: await refreshPendingCount() };
	}
	let synced = 0;
	try {
		const db = await openDB();
		const readTx = db.transaction(STORE_NAME, 'readonly');
		const allReq = readTx.objectStore(STORE_NAME).getAll();
		const items = await new Promise<OfflineMutation[]>((res, rej) => {
			allReq.onsuccess = () => res((allReq.result as OfflineMutation[]) || []);
			allReq.onerror = () => rej(allReq.error);
		});

		for (const item of items) {
			try {
				const body = { ...item.payload, idempotency_key: item.idempotencyKey };
				if (item.method === 'POST') {
					await api.post(item.endpoint, body);
				} else if (item.method === 'PUT') {
					await api.put(item.endpoint, body);
				} else {
					await api.patch(item.endpoint, body);
				}
				if (item.id !== undefined) {
					const delTx = db.transaction(STORE_NAME, 'readwrite');
					await new Promise<void>((res, rej) => {
						const r = delTx.objectStore(STORE_NAME).delete(item.id!);
						r.onsuccess = () => res();
						r.onerror = () => rej(r.error);
					});
				}
				synced++;
			} catch {
				// Stop replay on network error and keep remaining items intact
				break;
			}
		}
	} catch {}
	const remaining = await refreshPendingCount();
	return { synced, remaining };
}
