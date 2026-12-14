"use client"

import React, { useEffect, useState } from "react"
import { useParams, useRouter } from "next/navigation"
import { useI18n } from "@/lib/i18n"
import { AppShell } from "@/components/AppShell"
import { PageHeader } from "@/components/ui/PageHeader"
import { CardSkeleton } from "@/components/ui/Skeleton"
import { ErrorState } from "@/components/ui/ErrorState"
import { useToast } from "@/components/ui/Toast"
import { api } from "@/lib/api"

export default function EditFieldPage() {
  const { t } = useI18n()
  const params = useParams()
  const router = useRouter()
  const toast = useToast()
  const id = String(params?.id || "")
  const [form, setForm] = useState({ field_name: "", location: "", area_acres: "1", crop_type: "", soil_type: "", growth_stage: "" })
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState("")

  useEffect(() => {
    if (!id) return
    setLoading(true)
    api
      .get<any>(`/api/v1/fields/${id}`)
      .then((f) => {
        setForm({
          field_name: f.field_name || "",
          location: f.location || "",
          area_acres: String(f.area_acres || 1),
          crop_type: f.crop_type || "",
          soil_type: f.soil_type || "",
          growth_stage: f.growth_stage || "",
        })
      })
      .catch((err: any) => setError(err?.message || "Failed to load field details."))
      .finally(() => setLoading(false))
  }, [id])

  async function save(e: React.FormEvent) {
    e.preventDefault()
    setSaving(true)
    setError("")
    try {
      await api.put(`/api/v1/fields/${id}`, { ...form, area_acres: Number(form.area_acres) })
      toast.success(t("field.edited"))
      router.push(`/fields/${id}`)
    } catch (err: any) {
      setError(err?.message || "Could not save changes.")
      setSaving(false)
    }
  }

  return (
    <AppShell>
      <div className="max-w-xl space-y-5">
        <PageHeader
          title={t("field.edit")}
          subtitle={t("field.editHint")}
          backHref={`/fields/${id}`}
          backLabel="Back to Field"
        />

        {error && <ErrorState message={error} />}

        {loading ? (
          <CardSkeleton lines={5} />
        ) : (
          <form onSubmit={save} className="v-card p-5 sm:p-6 space-y-4">
            <div>
              <label htmlFor="edit-name" className="block text-[13px] font-medium mb-1">{t("field.name")}</label>
              <input id="edit-name" className="v-input min-h-[44px]" required value={form.field_name} onChange={(e) => setForm({ ...form, field_name: e.target.value })} />
            </div>
            <div>
              <label htmlFor="edit-location" className="block text-[13px] font-medium mb-1">{t("field.location")}</label>
              <input id="edit-location" className="v-input min-h-[44px]" required value={form.location} onChange={(e) => setForm({ ...form, location: e.target.value })} />
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div>
                <label htmlFor="edit-area" className="block text-[13px] font-medium mb-1">{t("field.area")}</label>
                <input id="edit-area" className="v-input min-h-[44px]" type="number" step="0.1" min="0.1" required value={form.area_acres} onChange={(e) => setForm({ ...form, area_acres: e.target.value })} />
              </div>
              <div>
                <label htmlFor="edit-crop" className="block text-[13px] font-medium mb-1">{t("field.crop")}</label>
                <input id="edit-crop" className="v-input min-h-[44px]" required value={form.crop_type} onChange={(e) => setForm({ ...form, crop_type: e.target.value })} />
              </div>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div>
                <label htmlFor="edit-soil" className="block text-[13px] font-medium mb-1">{t("field.soil")}</label>
                <input id="edit-soil" className="v-input min-h-[44px]" required value={form.soil_type} onChange={(e) => setForm({ ...form, soil_type: e.target.value })} />
              </div>
              <div>
                <label htmlFor="edit-stage" className="block text-[13px] font-medium mb-1">{t("field.stage")}</label>
                <input id="edit-stage" className="v-input min-h-[44px]" required value={form.growth_stage} onChange={(e) => setForm({ ...form, growth_stage: e.target.value })} />
              </div>
            </div>
            <div className="flex flex-wrap gap-2 pt-1">
              <button type="submit" disabled={saving} className="v-btn-primary min-h-[44px] px-5 text-[14px]">
                {saving ? "Saving..." : t("field.save")}
              </button>
              <button type="button" onClick={() => router.push(`/fields/${id}`)} className="v-btn-secondary min-h-[44px] px-4 text-[14px]">{t("field.cancel")} </button>
            </div>
          </form>
        )}
      </div>
    </AppShell>
  )
}
