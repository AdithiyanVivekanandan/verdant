"use client"

import React, { useEffect, useState } from "react"
import { useParams, useRouter } from "next/navigation"
import { AppShell } from "@/components/AppShell"
import { api } from "@/lib/api"

export default function EditFieldPage() {
  const params = useParams()
  const router = useRouter()
  const id = String(params?.id || "")
  const [form, setForm] = useState({ field_name: "", location: "", area_acres: "1", crop_type: "", soil_type: "", growth_stage: "" })
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    if (!id) return
    api.get<any>(`/api/v1/fields/${id}`).then((f) => {
      setForm({
        field_name: f.field_name || "",
        location: f.location || "",
        area_acres: String(f.area_acres || 1),
        crop_type: f.crop_type || "",
        soil_type: f.soil_type || "",
        growth_stage: f.growth_stage || "",
      })
    }).catch(() => {})
  }, [id])

  async function save(e: React.FormEvent) {
    e.preventDefault()
    setSaving(true)
    await api.put(`/api/v1/fields/${id}`, { ...form, area_acres: Number(form.area_acres) })
    router.push(`/fields/${id}`)
  }

  return (
    <AppShell>
      <div className="max-w-xl space-y-5">
        <h1 className="font-editorial text-[24px] font-semibold">Edit Field</h1>
        <form onSubmit={save} className="v-card p-6 space-y-4">
          <input className="v-input min-h-[44px]" required value={form.field_name} onChange={(e) => setForm({ ...form, field_name: e.target.value })} placeholder="Field name" />
          <input className="v-input min-h-[44px]" required value={form.location} onChange={(e) => setForm({ ...form, location: e.target.value })} placeholder="Location" />
          <input className="v-input min-h-[44px]" type="number" step="0.1" required value={form.area_acres} onChange={(e) => setForm({ ...form, area_acres: e.target.value })} placeholder="Area (acres)" />
          <input className="v-input min-h-[44px]" required value={form.crop_type} onChange={(e) => setForm({ ...form, crop_type: e.target.value })} placeholder="Crop" />
          <input className="v-input min-h-[44px]" required value={form.soil_type} onChange={(e) => setForm({ ...form, soil_type: e.target.value })} placeholder="Soil type" />
          <input className="v-input min-h-[44px]" required value={form.growth_stage} onChange={(e) => setForm({ ...form, growth_stage: e.target.value })} placeholder="Growth stage" />
          <button type="submit" disabled={saving} className="min-h-[44px] px-5 rounded-lg bg-[var(--accent)] text-white font-semibold text-[14px]">
            {saving ? "Saving..." : "Save Changes"}
          </button>
        </form>
      </div>
    </AppShell>
  )
}
