import { NextRequest, NextResponse } from "next/server"

function apiBase() {
  const configured = process.env.VERDANT_API_URL || process.env.API_PROXY_TARGET
  return (configured || (process.env.VERCEL ? "" : "http://127.0.0.1:8004")).replace(/\/$/, "")
}

async function proxy(req: NextRequest, { params }: { params: { path: string[] } }) {
  const path = (params.path || []).join("/")
  const search = req.nextUrl.search || ""
  const base = apiBase()
  if (!base) {
    return NextResponse.json({ detail: "The Verdant API URL is not configured" }, { status: 503 })
  }
  const target = `${base}/api/v1/${path}${search}`

  const headers = new Headers()
  const auth = req.headers.get("authorization")
  if (auth) headers.set("authorization", auth)
  const ct = req.headers.get("content-type")
  if (ct) headers.set("content-type", ct)
  for (const name of [
    "accept-language",
    "x-twilio-signature",
    "x-twilio-email-event-webhook-signature",
    "x-twilio-email-event-webhook-timestamp",
    "svix-id",
    "svix-timestamp",
    "svix-signature",
  ]) {
    const value = req.headers.get(name)
    if (value) headers.set(name, value)
  }

  const method = req.method.toUpperCase()
  let body: ArrayBuffer | undefined
  if (path === "speech/transcribe" && method === "POST" && req.body) {
    const chunks: Uint8Array[] = []
    let size = 0
    const reader = req.body.getReader()
    for (;;) {
      const { value, done } = await reader.read()
      if (done) break
      size += value.byteLength
      if (size > 4 * 1024 * 1024) {
        void reader.cancel().catch(() => {})
        return NextResponse.json({ detail: "The recording is too large" }, { status: 413 })
      }
      chunks.push(value)
    }
    const audio = new Uint8Array(size)
    let offset = 0
    for (const chunk of chunks) {
      audio.set(chunk, offset)
      offset += chunk.byteLength
    }
    body = audio.buffer
  } else if (method !== "GET" && method !== "HEAD") {
    body = await req.arrayBuffer()
  }

  const resHeaders = new Headers({ "Cache-Control": "private, no-store" })
  const deadline = path.startsWith("speech/") || path === "copilot/chat"
    ? AbortSignal.timeout(35_000)
    : method === "GET" || method === "HEAD" ? AbortSignal.timeout(20_000) : undefined
  const signal = deadline ? AbortSignal.any([req.signal, deadline]) : req.signal
  try {
    const upstream = await fetch(target, { method, headers, body, cache: "no-store", signal })
    for (const name of ["content-type", "content-disposition", "www-authenticate"]) {
      const value = upstream.headers.get(name)
      if (value) resHeaders.set(name, value)
    }
    const data = await upstream.arrayBuffer()
    return new NextResponse(data, { status: upstream.status, headers: resHeaders })
  } catch {
    const timedOut = deadline?.aborted === true
    return NextResponse.json(
      { detail: timedOut ? "The server took too long to respond. Try refreshing." : "Could not reach the Verdant API. Try again." },
      { status: timedOut ? 504 : 502, headers: { "Cache-Control": "private, no-store" } },
    )
  }
}

export const GET = proxy
export const POST = proxy
export const PUT = proxy
export const PATCH = proxy
export const DELETE = proxy
