"use client"

import { useEffect, useRef } from "react"
import { getToken } from "@/lib/api"

const API_BASE = process.env.NEXT_PUBLIC_API_URL || ""

export interface RealtimeEvent {
  event_id: string
  event_type: string
  field_id?: number
  timestamp: string
  payload: Record<string, any>
}

export function useRealtimeUpdates(onEvent: (event: RealtimeEvent) => void) {
  const onEventRef = useRef(onEvent)
  onEventRef.current = onEvent

  useEffect(() => {
    let cancelled = false
    let lastEventId = ""
    let retryTimer: ReturnType<typeof setTimeout> | null = null

    async function connect() {
      if (cancelled || (typeof navigator !== "undefined" && !navigator.onLine)) {
        return
      }
      const token = await getToken()
      if (!token || cancelled) return

      const controller = new AbortController()
      try {
        const headers: Record<string, string> = {
          Authorization: `Bearer ${token}`,
        }
        if (lastEventId) {
          headers["Last-Event-ID"] = lastEventId
        }
        const res = await fetch(`${API_BASE}/api/v1/realtime/stream`, {
          headers,
          signal: controller.signal,
        })
        if (!res.ok || !res.body) {
          throw new Error("SSE unavailable")
        }
        const reader = res.body.getReader()
        const decoder = new TextDecoder()
        let buffer = ""

        while (!cancelled) {
          const { value, done } = await reader.read()
          if (done) break
          buffer += decoder.decode(value, { stream: true })
          const chunks = buffer.split("\n\n")
          buffer = chunks.pop() || ""

          for (const chunk of chunks) {
            const lines = chunk.split("\n")
            let dataLine = ""
            let idLine = ""
            for (const line of lines) {
              if (line.startsWith("id:")) idLine = line.slice(3).trim()
              if (line.startsWith("data:")) dataLine = line.slice(5).trim()
            }
            if (idLine) lastEventId = idLine
            if (dataLine) {
              try {
                const parsed = JSON.parse(dataLine)
                if (parsed && parsed.event_type) {
                  onEventRef.current(parsed as RealtimeEvent)
                }
              } catch {
                // ignore malformed keepalive
              }
            }
          }
        }
      } catch {
        // Reconnect with backoff
      } finally {
        controller.abort()
        if (!cancelled) {
          retryTimer = setTimeout(connect, 10000)
        }
      }
    }

    connect()
    return () => {
      cancelled = true
      if (retryTimer) clearTimeout(retryTimer)
    }
  }, [])
}
