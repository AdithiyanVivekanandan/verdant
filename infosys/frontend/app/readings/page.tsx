"use client"

import React, { useEffect, useState } from "react"
import { AppShell } from "@/components/AppShell"
import { api } from "@/lib/api"

export default function ReadingsPage() {
  const [fields, setFields] = useState<any[]>([])
  const [fieldId, setFieldId] = useState("")
  const [moisture, setMoisture] = useState("")
  const [temp, setTemp] = useState("")
  const [readings, setReadings] = useState<any[]>([])
  const [msg, setMsg] = useState("")

  async function load(fid?: string) {
    const f = await api.get<any[]>("/api/v1/fields/")
    setFields(f)
    const active = fid || fieldId || (f[0] ? String(f[0].id) : "")
    if (active) {
      setFieldId(active)
      const r = await api.get<any[]>(`/api/v1/sensors/?field_id=${active}&limit=30`)
      setReadings(r)
    }
  }

  useEffect(() => {
    load().catch(() => {})
  }, [])

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    setMsg("")
    await api.post("/api/v1/sensors/readings", {
      field_id: Number(fieldId),
      moisture_percentage: Number(moisture),
      soil_temperature: temp ? Number(temp) : null,
    })
    setMoisture("")
    setTemp("")
    setMsg("Measurement recorded.")
    load(fieldId)
  }

  return (
    <AppShell>
      <div className="space-y-6 max-w-2xl">
        <h1 className="font-editorial text-[24px] font-semibold">Soil Moisture Readings</h1>
        {msg && <div className="p-3 rounded-lg bg-[var(--status-ok-bg)] text-[var(--status-ok-text)] text-[13px]">{msg}</div>}
        <form onSubmit={handleSubmit} className="v-card p-5 space-y-4">
          <div>
            <label className="block text-[13px] font-medium mb-1">Field</label>
            <select className="v-input min-h-[44px]" value={fieldId} onChange={(e) => { setFieldId(e.target.value); load(e.target.value) }}>
              {fields.map((f) => <option key={f.id} value={f.id}>{f.field_name}</option>)}
            </select>
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="block text-[13px] font-medium mb-1">Moisture (%)</label>
              <input className="v-input min-h-[44px]" type="number" step="0.1" min="0" max="100" required value={moisture} onChange={(e) => setMoisture(e.target.value)} />
            </div>
            <div>
              <label className="block text-[13px] font-medium mb-1">Soil Temp (°C, optional)</label>
              <input className="v-input min-h-[44px]" type="number" step="0.1" value={temp} onChange={(e) => setTemp(e.target.value)} />
            </div>
          </div>
          <button type="submit" disabled={!fieldId} className="min-h-[44px] px-5 rounded-lg bg-[var(--accent)] text-white font-semibold text-[14px]">
            Record Reading
          </button>
        </form>

        <div className="v-card p-5 space-y-2">
          <div className="font-semibold text-[15px]">History</div>
          {readings.map((r) => (
            <div key={r.id} className="flex justify-between text-[13px] border-b border-[var(--border-hairline)] pb-1.5">
              <span>{new Date(r.recorded_at).toLocaleString()}</span>
              <span className="font-semibold">{r.moisture_percentage}%</span>
            </div>
          ))}
        </div>
      </div>
    </AppShell>
  )
}
