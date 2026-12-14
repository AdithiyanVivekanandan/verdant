"use client"

import React, { useState } from "react"
import { useRouter } from "next/navigation"
import { useI18n } from "@/lib/i18n"
import { AppShell } from "@/components/AppShell"
import { PageHeader } from "@/components/ui/PageHeader"
import { ErrorState } from "@/components/ui/ErrorState"
import { useToast } from "@/components/ui/Toast"
import { api } from "@/lib/api"

export default function NewFieldPage() {
  const { t } = useI18n()
  const router = useRouter()
  const toast = useToast()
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
      toast.success(t("field.added"))
      router.push(`/fields/${created.id}`)
    } catch (err: any) {
      setError(err?.message || "Failed to register field.")
      setSaving(false)
    }
  }

  return (
    <AppShell>
      <div className="max-w-xl space-y-5">
        <PageHeader
          title={t("field.new")}
          subtitle={t("field.newHint")}
          backHref="/fields"
          backLabel="All Fields"
        />

        {error && <ErrorState message={error} />}

        <form onSubmit={handleSubmit} className="v-card p-5 sm:p-6 space-y-4">
          <div>
            <label htmlFor="field-name" className="block text-[13px] font-medium mb-1">{t("field.name")}</label>
            <input
              id="field-name"
              className="v-input min-h-[44px]"
              required
              value={form.field_name}
              onChange={(e) => setForm({ ...form, field_name: e.target.value })}
              placeholder={t("field.exampleName")}
            />
          </div>
          <div>
            <label htmlFor="field-loc" className="block text-[13px] font-medium mb-1">{t("field.location")}</label>
            <input
              id="field-loc"
              className="v-input min-h-[44px]"
              required
              value={form.location}
              onChange={(e) => setForm({ ...form, location: e.target.value })}
              placeholder={t("field.exampleVillage")}
            />
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <label htmlFor="field-area" className="block text-[13px] font-medium mb-1">{t("field.area")}</label>
              <input
                id="field-area"
                className="v-input min-h-[44px]"
                type="number"
                step="0.1"
                min="0.1"
                required
                value={form.area_acres}
                onChange={(e) => setForm({ ...form, area_acres: e.target.value })}
              />
            </div>
            <div>
              <label htmlFor="field-crop" className="block text-[13px] font-medium mb-1">{t("field.crop")}</label>
              <input
                id="field-crop"
                className="v-input min-h-[44px]"
                required
                value={form.crop_type}
                onChange={(e) => setForm({ ...form, crop_type: e.target.value })}
              />
            </div>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <label htmlFor="field-soil" className="block text-[13px] font-medium mb-1">{t("field.soil")}</label>
              <input
                id="field-soil"
                className="v-input min-h-[44px]"
                required
                value={form.soil_type}
                onChange={(e) => setForm({ ...form, soil_type: e.target.value })}
              />
            </div>
            <div>
              <label htmlFor="field-stage" className="block text-[13px] font-medium mb-1">{t("field.stage")}</label>
              <input
                id="field-stage"
                className="v-input min-h-[44px]"
                required
                value={form.growth_stage}
                onChange={(e) => setForm({ ...form, growth_stage: e.target.value })}
              />
            </div>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <label htmlFor="field-lat" className="block text-[13px] font-medium mb-1">{t("field.lat")}</label>
              <input
                id="field-lat"
                className="v-input min-h-[44px]"
                type="number"
                step="any"
                value={form.latitude}
                onChange={(e) => setForm({ ...form, latitude: e.target.value })}
                placeholder="12.5218"
              />
            </div>
            <div>
              <label htmlFor="field-lng" className="block text-[13px] font-medium mb-1">{t("field.lon")}</label>
              <input
                id="field-lng"
                className="v-input min-h-[44px]"
                type="number"
                step="any"
                value={form.longitude}
                onChange={(e) => setForm({ ...form, longitude: e.target.value })}
                placeholder="76.8951"
              />
            </div>
          </div>
          <button type="submit" disabled={saving} className="v-btn-primary w-full min-h-[44px] text-[14px]">
            {saving ? "Saving..." : t("field.create")}
          </button>
        </form>
      </div>
    </AppShell>
  )
}
