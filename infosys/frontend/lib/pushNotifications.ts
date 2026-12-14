import { registerServiceWorker } from "@/lib/serviceWorker"
import { api } from "@/lib/api"

export type PushPermissionState = "granted" | "denied" | "default" | "unsupported"

export function getPushSupportAndPermission(): {
  supported: boolean
  permission: PushPermissionState
} {
  if (
    typeof window === "undefined" ||
    !("serviceWorker" in navigator) ||
    !("PushManager" in window) ||
    !("Notification" in window)
  ) {
    return { supported: false, permission: "unsupported" }
  }
  return {
    supported: true,
    permission: Notification.permission as PushPermissionState,
  }
}

function urlBase64ToUint8Array(base64String: string): Uint8Array {
  const padding = "=".repeat((4 - (base64String.length % 4)) % 4)
  const base64 = (base64String + padding).replace(/-/g, "+").replace(/_/g, "/")
  const rawData = window.atob(base64)
  const outputArray = new Uint8Array(rawData.length)
  for (let i = 0; i < rawData.length; ++i) {
    outputArray[i] = rawData.charCodeAt(i)
  }
  return outputArray
}

export async function subscribeBrowserPush(deviceLabel = ""): Promise<{
  ok: boolean
  reason?: string
  subscriptionId?: string
}> {
  const { supported } = getPushSupportAndPermission()
  if (!supported) {
    return { ok: false, reason: "Push notifications are not supported in this browser." }
  }

  const permission = await Notification.requestPermission()
  if (permission !== "granted") {
    return { ok: false, reason: "Browser notification permission was denied." }
  }

  const vapid = await api.get<{ public_key: string; configured: boolean }>(
    "/api/v1/notifications/push/vapid-public-key"
  )
  if (!vapid.configured || !vapid.public_key) {
    return { ok: false, reason: "Server VAPID public key is not configured yet." }
  }

  await registerServiceWorker()
  let deadline: ReturnType<typeof setTimeout> | undefined
  const registration = await Promise.race([
    navigator.serviceWorker.ready,
    new Promise<never>((_, reject) => {
      deadline = setTimeout(() => reject(new Error("Browser notifications could not start. Reload and try again.")), 8000)
    }),
  ]).finally(() => clearTimeout(deadline))

  const applicationServerKey = urlBase64ToUint8Array(vapid.public_key)
  let sub = await registration.pushManager.getSubscription()
  const previousKey = sub?.options.applicationServerKey
  if (previousKey) {
    const key = new Uint8Array(previousKey)
    if (key.length !== applicationServerKey.length || key.some((byte, index) => byte !== applicationServerKey[index])) {
      await unsubscribeBrowserPush()
      sub = null
    }
  }
  if (!sub) {
    sub = await registration.pushManager.subscribe({
      userVisibleOnly: true,
      applicationServerKey: applicationServerKey as BufferSource,
    })
  }

  const raw = sub.toJSON()
  const saved = await api.post<{ id: string }>("/api/v1/notifications/push/subscribe", {
    endpoint: raw.endpoint,
    keys: raw.keys,
    expiration_time: raw.expirationTime ?? null,
    device_label: deviceLabel || navigator.platform || "Web Browser",
  })
  return { ok: true, subscriptionId: saved.id }
}

export async function unsubscribeBrowserPush(): Promise<void> {
  if (typeof window === "undefined" || !("serviceWorker" in navigator)) return
  const reg = await navigator.serviceWorker.getRegistration("/")
  if (!reg) return
  const sub = await reg.pushManager.getSubscription()
  if (sub) {
    const endpoint = sub.endpoint
    try {
      await api.del(`/api/v1/notifications/push/subscribe?endpoint=${encodeURIComponent(endpoint)}`, {
        signal: AbortSignal.timeout(5000),
      })
    } finally {
      await sub.unsubscribe()
    }
  }
}
