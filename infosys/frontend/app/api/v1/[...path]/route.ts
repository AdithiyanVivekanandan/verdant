import { NextRequest, NextResponse } from "next/server"

const API_BASE = () => (process.env.VERDANT_API_URL || process.env.API_PROXY_TARGET || "http://127.0.0.1:8004").replace(/\/$/, "")

async function proxy(req: NextRequest, { params }: { params: { path: string[] } }) {
  const path = (params.path || []).join("/")
  const search = req.nextUrl.search || ""
  const target = `${API_BASE()}/api/v1/${path}${search}`

  const headers = new Headers()
  const auth = req.headers.get("authorization")
  if (auth) headers.set("authorization", auth)
  const ct = req.headers.get("content-type")
  if (ct) headers.set("content-type", ct)
  const lang = req.headers.get("accept-language")
  if (lang) headers.set("accept-language", lang)

  const method = req.method.toUpperCase()
  const body = method === "GET" || method === "HEAD" ? undefined : await req.arrayBuffer()

  const upstream = await fetch(target, { method, headers, body, cache: "no-store" })
  const resHeaders = new Headers()
  const upCt = upstream.headers.get("content-type")
  if (upCt) resHeaders.set("content-type", upCt)
  const data = await upstream.arrayBuffer()
  return new NextResponse(data, { status: upstream.status, headers: resHeaders })
}

export const GET = proxy
export const POST = proxy
export const PUT = proxy
export const PATCH = proxy
export const DELETE = proxy
