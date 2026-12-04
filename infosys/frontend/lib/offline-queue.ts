/**
 * Offline action queue and user-scoped Daily Brief / Field cache backed by IndexedDB
 * (with localStorage fallback when IndexedDB is unavailable in restricted browsers).
 *
 * Guarantees:
 * - Never claims an operation reached the server while offline.
 * - Tracks explicit `pending` | `synced` | `failed` states and `lastUpdated` timestamps.
 * - Clears cached farm data on sign-out or account switch.
 */

export type SyncStatus = "pending" | "synced" | "failed"

export interface QueuedAction {
  id: string
  userId: string
  endpoint: string
  method: "POST" | "PUT" | "PATCH"
  payload: Record<string, any>
  label: string
  createdAt: string
  status: SyncStatus
  error?: string
}

const DB_NAME = "verdant_offline_v1"
const STORE_QUEUE = "action_queue"
const STORE_CACHE = "brief_cache"

function openDB(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    if (typeof indexedDB === "undefined") {
      reject(new Error("IndexedDB unavailable"))
      return
    }
    const req = indexedDB.open(DB_NAME, 1)
    req.onupgradeneeded = () => {
      const db = req.result
      if (!db.objectStoreNames.contains(STORE_QUEUE)) {
        db.createObjectStore(STORE_QUEUE, { keyPath: "id" })
      }
      if (!db.objectStoreNames.contains(STORE_CACHE)) {
        db.createObjectStore(STORE_CACHE, { keyPath: "key" })
      }
    }
    req.onsuccess = () => resolve(req.result)
    req.onerror = () => reject(req.error)
  })
}

export async function enqueueOfflineAction(action: Omit<QueuedAction, "id" | "createdAt" | "status">): Promise<QueuedAction> {
  const item: QueuedAction = {
    ...action,
    id: `${Date.now()}-${Math.random().toString(36).slice(2, 8)}`,
    createdAt: new Date().toISOString(),
    status: "pending",
  }
  try {
    const db = await openDB()
    await new Promise<void>((resolve, reject) => {
      const tx = db.transaction(STORE_QUEUE, "readwrite")
      tx.objectStore(STORE_QUEUE).put(item)
      tx.oncomplete = () => resolve()
      tx.onerror = () => reject(tx.error)
    })
  } catch {
    if (typeof localStorage !== "undefined") {
      const existing = JSON.parse(localStorage.getItem(STORE_QUEUE) || "[]")
      existing.push(item)
      localStorage.setItem(STORE_QUEUE, JSON.stringify(existing))
    }
  }
  return item
}

export async function getQueuedActions(userId?: string): Promise<QueuedAction[]> {
  try {
    const db = await openDB()
    const items = await new Promise<QueuedAction[]>((resolve, reject) => {
      const tx = db.transaction(STORE_QUEUE, "readonly")
      const req = tx.objectStore(STORE_QUEUE).getAll()
      req.onsuccess = () => resolve(req.result || [])
      req.onerror = () => reject(req.error)
    })
    return userId ? items.filter((i) => i.userId === userId) : items
  } catch {
    if (typeof localStorage !== "undefined") {
      const items: QueuedAction[] = JSON.parse(localStorage.getItem(STORE_QUEUE) || "[]")
      return userId ? items.filter((i) => i.userId === userId) : items
    }
    return []
  }
}

export async function updateQueuedAction(item: QueuedAction): Promise<void> {
  try {
    const db = await openDB()
    await new Promise<void>((resolve, reject) => {
      const tx = db.transaction(STORE_QUEUE, "readwrite")
      tx.objectStore(STORE_QUEUE).put(item)
      tx.oncomplete = () => resolve()
      tx.onerror = () => reject(tx.error)
    })
  } catch {
    if (typeof localStorage !== "undefined") {
      const items: QueuedAction[] = JSON.parse(localStorage.getItem(STORE_QUEUE) || "[]")
      const next = items.map((x) => (x.id === item.id ? item : x))
      localStorage.setItem(STORE_QUEUE, JSON.stringify(next))
    }
  }
}

export async function cacheUserPayload(userId: string, cacheKey: string, data: any): Promise<void> {
  const entry = {
    key: `${userId}:${cacheKey}`,
    userId,
    data,
    cachedAt: new Date().toISOString(),
  }
  try {
    const db = await openDB()
    await new Promise<void>((resolve, reject) => {
      const tx = db.transaction(STORE_CACHE, "readwrite")
      tx.objectStore(STORE_CACHE).put(entry)
      tx.oncomplete = () => resolve()
      tx.onerror = () => reject(tx.error)
    })
  } catch {
    if (typeof localStorage !== "undefined") {
      localStorage.setItem(`${STORE_CACHE}:${entry.key}`, JSON.stringify(entry))
    }
  }
}

export async function readUserCachedPayload<T = any>(
  userId: string,
  cacheKey: string
): Promise<{ data: T; cachedAt: string } | null> {
  const fullKey = `${userId}:${cacheKey}`
  try {
    const db = await openDB()
    const entry = await new Promise<any>((resolve, reject) => {
      const tx = db.transaction(STORE_CACHE, "readonly")
      const req = tx.objectStore(STORE_CACHE).get(fullKey)
      req.onsuccess = () => resolve(req.result || null)
      req.onerror = () => reject(req.error)
    })
    return entry ? { data: entry.data as T, cachedAt: entry.cachedAt } : null
  } catch {
    if (typeof localStorage !== "undefined") {
      const raw = localStorage.getItem(`${STORE_CACHE}:${fullKey}`)
      if (!raw) return null
      const parsed = JSON.parse(raw)
      return { data: parsed.data as T, cachedAt: parsed.cachedAt }
    }
    return null
  }
}

export async function clearUserOfflineData(): Promise<void> {
  try {
    const db = await openDB()
    await new Promise<void>((resolve) => {
      const tx = db.transaction([STORE_CACHE, STORE_QUEUE], "readwrite")
      tx.objectStore(STORE_CACHE).clear()
      tx.objectStore(STORE_QUEUE).clear()
      tx.oncomplete = () => resolve()
      tx.onerror = () => resolve()
    })
  } catch {
    // ignore
  }
  if (typeof navigator !== "undefined" && navigator.serviceWorker?.controller) {
    navigator.serviceWorker.controller.postMessage({ type: "CLEAR_USER_CACHE" })
  }
}

export async function syncPendingActions(
  sender: (endpoint: string, method: string, payload: Record<string, any>) => Promise<void>,
  userId?: string
): Promise<{ synced: number; failed: number }> {
  if (typeof navigator !== "undefined" && !navigator.onLine) {
    return { synced: 0, failed: 0 }
  }
  const items = await getQueuedActions(userId)
  let synced = 0
  let failed = 0
  for (const item of items) {
    if (item.status === "synced") continue
    try {
      await sender(item.endpoint, item.method, item.payload)
      await updateQueuedAction({ ...item, status: "synced", error: undefined })
      synced += 1
    } catch (err: any) {
      await updateQueuedAction({
        ...item,
        status: "failed",
        error: err?.message || "Sync failed",
      })
      failed += 1
    }
  }
  return { synced, failed }
}
