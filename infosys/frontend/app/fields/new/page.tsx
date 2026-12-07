"use client"

import React, { useState } from "react"
import { useRouter } from "next/navigation"
import { AppShell } from "@/components/AppShell"
import { api } from "@/lib/api"

export default function NewFieldPage() {
  const router = useRouter()
  const [form, setForm] = useState({
    field_name: "",
    location: "",
    area_acres: "1.5",
    crop_type: "Tomato",
    soil_type: "Clay Loam",
    growth_stage: "Vegetative",
    latitude: "",
    longitude: "",
  })
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState("")

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    setSaving(true)
    setError("")
    try {
      const created = await api.post<any>("/api/v1/fields/", {
        ...form,
        area_acres: Number(form.area_acres),
        latitude: form.latitude ? Number(form.latitude) : null,
        longitude: form.longitude ? Number(form.longitude) : null,
      })
      router.push(`/fields/${created.id}`)
    } catch (err: any) {
      setError(err?.message || "Failed to register field.")
      setSaving(false)
    }
  }

  return (
    <AppShell>
      <div className="max-w-xl space-y-5">
        <h1 className="font-editorial text-[24px] font-semibold">Register New Field</h1>
        {error && <div className="p-3 rounded-lg bg-[var(--status-danger-bg)] text-[var(--status-danger-text)] text-[13px]">{error}</div>}
        <form onSubmit={handleSubmit} className="v-card p-6 space-y-4">
          <div>
            <label className="block text-[13px] font-medium mb-1">Field Name</label>
            <input className="v-input min-h-[44px]" required value={form.field_name} onChange={(e) => setForm({ ...form, field_name: e.target.value })} placeholder="North Tomato Plot" />
          </div>
          <div>
            <label className="block text-[13px] font-medium mb-1">Location / Village</label>
            <input className="v-input min-h-[44px]" required value={form.location} onChange={(e) => setForm({ ...form, location: e.target.value })} placeholder="Mandya, Karnataka" />
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="block text-[13px] font-medium mb-1">Area (acres)</label>
              <input className="v-input min-h-[44px]" type="number" step="0.1" min="0.1" required value={form.area_acres} onChange={(e) => setForm({ ...form, area_acres: e.target.value })} />
            </div>
            <div>
              <label className="block text-[13px] font-medium mb-1">Crop</label>
              <input className="v-input min-h-[44px]" required value={form.crop_type} onChange={(e) => setForm({ ...form, crop_type: e.target.value })} />
            </div>
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="block text-[13px] font-medium mb-1">Soil Type</label>
              <input className="v-input min-h-[44px]" required value={form.soil_type} onChange={(e) => setForm({ ...form, soil_type: e.target.value })} />
            </div>
            <div>
              <label className="block text-[13px] font-medium mb-1">Growth Stage</label>
              <input className="v-input min-h-[44px]" required value={form.growth_stage} onChange={(e) => setForm({ ...form, growth_stage: e.target.value })} />
            </div>
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="block text-[13px] font-medium mb-1">Latitude (optional)</label>
              <input className="v-input min-h-[44px]" type="number" step="any" value={form.latitude} onChange={(e) => setForm({ ...form, latitude: e.target.value })} />
            </div>
            <div>
              <label className="block text-[13px] font-medium mb-1">Longitude (optional)</label>
              <input className="v-input min-h-[44px]" type="number" step="any" value={form.longitude} onChange={(e) => setForm({ ...form, longitude: e.target.value })} />
            </div>
          </div>
          <button type="submit" disabled={saving} className="w-full min-h-[44px] rounded-lg bg-[var(--accent)] text-white font-semibold text-[14px]">
            {saving ? "Saving..." : "Create Field"}
          </button>
        </form>
      </div>
    </AppShell>
  )
}
