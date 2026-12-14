"use client"

import { useI18n } from "@/lib/i18n"

import { useCallback, useEffect, useState } from "react"
import { api } from "@/lib/api"

interface CropEstimate {
  expected_harvest_date: string | null
  marketable_yield_kg_per_acre: number | null
  expected_price_inr_per_kg: number | null
  expected_total_production_cost_inr: number | null
  estimated_revenue_inr: number | null
  estimated_profit_after_recorded_costs_inr: number | null
  input_source: string | null
}

interface CropCycle {
  id: string
  crop_type: string
  sowing_date: string
  current_stage: string
  status: string
  estimate: CropEstimate
}

const inputFields = [
  { name: "expected_harvest_date", label: "cycle.harvest", type: "date" },
  { name: "marketable_yield_kg_per_acre", label: "cycle.yield", type: "number" },
  { name: "selling_price_inr_per_kg", label: "cycle.price", type: "number" },
  { name: "production_cost_inr", label: "cycle.costs", type: "number" },
  { name: "estimate_source", label: "cycle.source", type: "text" },
]

export function CropCycleCard({ fieldId, defaultCrop, onChange }: {
  fieldId: string
  defaultCrop: string
  onChange: () => void
}) {
  const { lang, t } = useI18n()
  const money = new Intl.NumberFormat(`${lang}-IN`, { style: "currency", currency: "INR", maximumFractionDigits: 2 })
  const path = `/api/v1/fields/${fieldId}/crop-cycles`
  const [cycles, setCycles] = useState<CropCycle[] | null>(null)
  const [error, setError] = useState("")
  const [saving, setSaving] = useState(false)

  const load = useCallback(async () => {
    try {
      const rows = await api.get<CropCycle[]>(path)
      setCycles(rows)
      setError("")
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("cycle.unavailable"))
    }
  }, [path, t])

  useEffect(() => { void load() }, [load])

  async function save(action: () => Promise<unknown>) {
    setSaving(true)
    setError("")
    try {
      await action()
      await load()
      onChange()
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("cycle.saveError"))
    } finally {
      setSaving(false)
    }
  }

  return (
    <section className="v-card p-5 space-y-4">
      <h2 className="text-[15px] font-semibold">{t("cycle.title")}</h2>
      {error && <p role="alert" className="text-[13px]">{error} <button type="button" onClick={load}>{t("cycle.reload")}</button></p>}
      {!cycles && !error && <p role="status">{t("cycle.loading")}</p>}
      {cycles && !cycles.some((cycle) => cycle.status === "active") && (
        <form className="grid gap-3 sm:grid-cols-3" onSubmit={(event) => {
          event.preventDefault()
          const values = Object.fromEntries(new FormData(event.currentTarget))
          void save(() => api.post(path, values))
        }}>
          <label className="text-[13px]">{t("cycle.crop")} <input className="v-input" name="crop_type" required defaultValue={defaultCrop} /></label>
          <label className="text-[13px]">{t("cycle.sowing")} <input className="v-input" name="sowing_date" required type="date" /></label>
          <label className="text-[13px]">{t("cycle.stage")} <input className="v-input" name="current_stage" required /></label>
          <button type="submit" className="v-btn-secondary" disabled={saving}>{t("cycle.start")}</button>
        </form>
      )}
      {cycles?.map((cycle) => {
        const estimate = cycle.estimate
        const values: Record<string, string | number | null> = {
          expected_harvest_date: estimate.expected_harvest_date,
          marketable_yield_kg_per_acre: estimate.marketable_yield_kg_per_acre,
          selling_price_inr_per_kg: estimate.expected_price_inr_per_kg,
          production_cost_inr: estimate.expected_total_production_cost_inr,
          estimate_source: estimate.input_source,
        }
        return (
          <details key={cycle.id} open={cycle.status === "active"} className="space-y-3">
            <summary className="cursor-pointer text-[13px] font-medium">{cycle.crop_type} · {cycle.sowing_date} · {cycle.status}</summary>
            {cycle.status === "active" && (
              <form className="flex items-end flex-wrap gap-2" key={cycle.current_stage} onSubmit={(event) => {
                event.preventDefault()
                const values = Object.fromEntries(new FormData(event.currentTarget))
                void save(() => api.patch(`${path}/${cycle.id}`, values))
              }}>
                <label className="text-[13px]">{t("cycle.stage")} <input className="v-input" name="current_stage" defaultValue={cycle.current_stage} required /></label>
                <button type="submit" className="v-btn-secondary" disabled={saving}>{t("cycle.saveStage")}</button>
                <button type="button" className="v-btn-secondary" disabled={saving}
                  onClick={() => save(() => api.patch(`${path}/${cycle.id}`, { status: "completed" }))}>{t("cycle.complete")}</button>
              </form>
            )}
            <p className="text-[13px]">{t("cycle.revenue")} {estimate.estimated_revenue_inr === null ? "unavailable" : money.format(estimate.estimated_revenue_inr)}
              {" · "}{t("cycle.profit")} {estimate.estimated_profit_after_recorded_costs_inr === null ? "unavailable" : money.format(estimate.estimated_profit_after_recorded_costs_inr)}
            </p>
            <form className="grid gap-3 sm:grid-cols-3" onSubmit={(event) => {
              event.preventDefault()
              const form = new FormData(event.currentTarget)
              const payload = Object.fromEntries(inputFields.map(({ name, type }) => {
                const value = String(form.get(name) ?? "").trim()
                return [name, value ? (type === "number" ? Number(value) : value) : null]
              }))
              void save(() => api.put(`${path}/${cycle.id}/estimate`, payload))
            }}>
              {inputFields.map(({ name, label, type }) => (
                <label className="text-[13px]" key={name}>
                  {t(label)}
                  <input className="v-input" name={name} type={type} defaultValue={values[name] ?? ""}
                    min={type === "number" ? 0 : undefined} step={type === "number" ? "any" : undefined}
                    required={name === "estimate_source"} maxLength={name === "estimate_source" ? 256 : undefined} />
                </label>
              ))}
              <button type="submit" className="v-btn-secondary self-end" disabled={saving}>{t("cycle.saveInputs")}</button>
            </form>
          </details>
        )
      })}
    </section>
  )
}
