export class ApiError extends Error {
  status: number
  detail: unknown
  constructor(status: number, message: string, detail?: unknown) {
    super(message)
    this.status = status
    this.detail = detail
  }
}

const TOKEN_KEY = "verdant_token"

export function getAuthToken(): string | null {
  if (typeof window === "undefined") return null
  return localStorage.getItem(TOKEN_KEY)
}

export function setAuthToken(token: string | null) {
  if (typeof window === "undefined") return
  if (token) {
    localStorage.setItem(TOKEN_KEY, token)
  } else {
    localStorage.removeItem(TOKEN_KEY)
  }
}

export function authReturnPath(path: string | null): string | null {
  return path && /^(?:\/alerts|\/supervisor)(?:\?|$)/.test(path) ? path : null
}

async function request<T>(
  path: string,
  opts: RequestInit & { skipAuth?: boolean } = {}
): Promise<T> {
  const { skipAuth, headers: extraHeaders, ...rest } = opts
  const headers: Record<string, string> = {
    "Content-Type": "application/json",
    ...((extraHeaders as Record<string, string>) || {}),
  }
  if (!skipAuth) {
    const token = getAuthToken()
    if (token) headers["Authorization"] = `Bearer ${token}`
  }

  const res = await fetch(path, { ...rest, headers })
  const ct = res.headers.get("content-type") || ""
  const body = ct.includes("application/json") ? await res.json().catch(() => null) : await res.text().catch(() => "")

  if (!res.ok) {
    if (res.status === 401 && !skipAuth && typeof window !== "undefined") {
      setAuthToken(null)
      if (!window.location.pathname.startsWith("/login") && !window.location.pathname.startsWith("/auth")) {
        const next = authReturnPath(window.location.pathname + window.location.search)
        window.location.href = next ? `/login?next=${encodeURIComponent(next)}` : "/login"
      }
    }
    const msg =
      body && typeof body === "object" && "detail" in body
        ? String((body as any).detail)
        : typeof body === "string" && body
          ? body
          : `Request failed (${res.status})`
    throw new ApiError(res.status, msg, body)
  }
  return body as T
}

export const api = {
  get: <T>(path: string, opts?: RequestInit & { skipAuth?: boolean }) =>
    request<T>(path, { ...opts, method: "GET" }),
  post: <T>(path: string, data?: unknown, opts?: RequestInit & { skipAuth?: boolean }) =>
    request<T>(path, { ...opts, method: "POST", body: data !== undefined ? JSON.stringify(data) : undefined }),
  put: <T>(path: string, data?: unknown, opts?: RequestInit & { skipAuth?: boolean }) =>
    request<T>(path, { ...opts, method: "PUT", body: data !== undefined ? JSON.stringify(data) : undefined }),
  patch: <T>(path: string, data?: unknown, opts?: RequestInit & { skipAuth?: boolean }) =>
    request<T>(path, { ...opts, method: "PATCH", body: data !== undefined ? JSON.stringify(data) : undefined }),
  del: <T>(path: string, opts?: RequestInit & { skipAuth?: boolean }) =>
    request<T>(path, { ...opts, method: "DELETE" }),
}
