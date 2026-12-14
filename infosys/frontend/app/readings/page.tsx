"use client"

import React, { useCallback, useEffect, useState } from "react"
import { useI18n } from "@/lib/i18n"
import { AppShell } from "@/components/AppShell"
import { PageHeader } from "@/components/ui/PageHeader"
import { CardSkeleton } from "@/components/ui/Skeleton"
import { EmptyState } from "@/components/ui/EmptyState"
import { ErrorState } from "@/components/ui/ErrorState"
import { useToast } from "@/components/ui/Toast"
import { api } from "@/lib/api"
import { Activity } from "lucide-react"

export default function ReadingsPage() {
  const { lang, t } = useI18n()
  const toast = useToast()
  const [fields, setFields] = useState<any[]>([])
  const [fieldId, setFieldId] = useState("")
  const [moisture, setMoisture] = useState("")
  const [temp, setTemp] = useState("")
  const [readings, setReadings] = useState<any[]>([])
  const [loading, setLoading] = useState(true)
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState("")

  const load = useCallback(async (fid?: string) => {
    setLoading(true)
    setError("")
    try {
      const f = await api.get<any[]>("/api/v1/fields/")
      setFields(f)
      const active = fid || fieldId || (f[0] ? String(f[0].id) : "")
      if (active) {
        setFieldId(active)
        const r = await api.get<any[]>(`/api/v1/sensors/?field_id=${active}&limit=30`)
        setReadings(Array.isArray(r) ? r : [])
      }
    } catch (err: any) {
      setError("readings.loadError")
    } finally {
      setLoading(false)
    }
  }, [fieldId])

  useEffect(() => {
    load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    setSubmitting(true)
    try {
      await api.post("/api/v1/sensors/readings", {
        field_id: Number(fieldId),
        moisture_percentage: Number(moisture),
        soil_temperature: temp ? Number(temp) : null,
      })
      setMoisture("")
      setTemp("")
      toast.success(t("readings.saved"))
      await load(fieldId)
    } catch (err: any) {
      toast.error(t("readings.saveError"))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <AppShell>
      <div className="space-y-6 max-w-2xl">
        <PageHeader
          title={t("readings.title")}
          subtitle={t("readings.subtitle")}
        />

        {error && <ErrorState message={t(error)} onRetry={() => load(fieldId)} />}

        <form onSubmit={handleSubmit} className="v-card p-5 space-y-4">
          <div>
            <label htmlFor="reading-field" className="block text-[13px] font-medium mb-1">{t("common.field")}</label>
            <select
              id="reading-field"
              className="v-input min-h-[44px]"
              value={fieldId}
              onChange={(e) => {
                setFieldId(e.target.value)
                load(e.target.value)
              }}
            >
              {fields.map((f) => (
                <option key={f.id} value={f.id}>
                  {f.field_name} ({f.crop_type})
                </option>
              ))}
            </select>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <label htmlFor="reading-moisture" className="block text-[13px] font-medium mb-1">{t("common.moisture")}</label>
              <input
                id="reading-moisture"
                className="v-input min-h-[44px]"
                type="number"
                step="0.1"
                min="0"
                max="100"
                required
                placeholder="e.g. 38.5"
                value={moisture}
                onChange={(e) => setMoisture(e.target.value)}
              />
            </div>
            <div>
              <label htmlFor="reading-temp" className="block text-[13px] font-medium mb-1">{t("common.soilTemp")}</label>
              <input
                id="reading-temp"
                className="v-input min-h-[44px]"
                type="number"
                step="0.1"
                placeholder="e.g. 24.2"
                value={temp}
                onChange={(e) => setTemp(e.target.value)}
              />
            </div>
          </div>

          <button type="submit" disabled={!fieldId || submitting} className="v-btn-primary min-h-[44px] px-5 text-[14px]">
            {submitting ? t("readings.recording") : t("readings.record")}
          </button>
        </form>

        {loading ? (
          <CardSkeleton lines={4} />
        ) : readings.length === 0 ? (
          <EmptyState
            icon={<Activity size={20} />}
            title={t("readings.empty")}
            description={t("readings.first")}
          />
        ) : (
          <div className="v-card p-5 space-y-3">
            <div className="font-semibold text-[15px]">{t("readings.history")}</div>
            <div className="divide-y divide-[var(--border-hairline)]">
              {readings.map((r) => (
                <div key={r.id} className="flex items-center justify-between py-2.5 text-[13px]">
                  <span className="text-[var(--text-secondary)]">
                    {new Date(r.recorded_at).toLocaleString(`${lang}-IN`)}
                  </span>
                  <div className="flex items-center gap-3 mono">
                    {r.soil_temperature != null && (
                      <span className="text-[var(--text-muted)]">{r.soil_temperature}°C</span>
                    )}
                    <span className="font-semibold text-[var(--accent)]">{r.moisture_percentage}%</span>
                  </div>
                </div>
              ))}
            </div>
          </div>
        )}
      </div>
    </AppShell>
  )
}
