"use client"

import React, { useEffect, useState } from "react"
import { AppShell } from "@/components/AppShell"
import { api } from "@/lib/api"

export default function DiagnosticsPage() {
  const [health, setHealth] = useState<any>(null)
  const [ai, setAi] = useState<any>(null)
  const [ml, setMl] = useState<any>(null)

  useEffect(() => {
    Promise.all([
      api.get("/api/v1/health/detailed").catch(() => null),
      api.get("/api/v1/copilot/diagnostics").catch(() => null),
      api.get("/api/v1/ml/models/status").catch(() => null),
    ]).then(([h, a, m]) => {
      setHealth(h)
      setAi(a)
      setMl(m)
    })
  }, [])

  return (
    <AppShell>
      <div className="max-w-2xl space-y-4">
        <h1 className="font-editorial text-[24px] font-semibold">System Diagnostics</h1>
        <div className="v-card p-5 text-[13px] space-y-2">
          <div><strong>Backend & TimescaleDB:</strong> {JSON.stringify(health)}</div>
          <div><strong>AI Providers:</strong> {JSON.stringify(ai)}</div>
          <div><strong>ML Model:</strong> {ml?.model_name} ({ml?.status})</div>
        </div>
      </div>
    </AppShell>
  )
}
