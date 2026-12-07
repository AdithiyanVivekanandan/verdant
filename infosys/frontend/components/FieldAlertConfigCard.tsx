"use client"

import React, { useCallback, useEffect, useState } from "react"
import { api } from "@/lib/api"
import { BellRing, RotateCcw, Play } from "lucide-react"

interface AlertCfg {
  id?: string
  alert_type: string
  enabled: boolean
  threshold_min: number | null
  threshold_max: number | null
  threshold_unit: string
  severity: string
  confidence_min: number
  cooldown_minutes: number
  hysteresis: number
  updated_at?: string | null
  version?: number
}

const ALERT_LABELS: Record<string, string> = {
  moisture_low: "Low Soil Moisture",
  moisture_high: "Excess Soil Moisture",
  predicted_moisture_low_24h: "24h Predicted Moisture Drop (ML)",
  soil_ph_out_of_range: "Soil pH Out of Range",
  heavy_rain_forecast: "Heavy Rain Forecast",
  sensor_stale: "Sensor Data Delayed",
}

export function FieldAlertConfigCard({ fieldId }: { fieldId: string }) {
  const [configs, setConfigs] = useState<AlertCfg[]>([])
  const [saving, setSaving] = useState(false)
  const [evaluating, setEvaluating] = useState(false)
  const [msg, setMsg] = useState("")
  const [err, setErr] = useState("")

  const load = useCallback(async () => {
    try {
      const res = await api.get<{ configs: AlertCfg[] }>(`/api/v1/fields/${fieldId}/alert-config`)
      setConfigs(res.configs || [])
    } catch {
      // ignore
    }
  }, [fieldId])

  useEffect(() => {
    load()
  }, [load])

  function updateItem(idx: number, patch: Partial<AlertCfg>) {
    setConfigs((prev) => prev.map((c, i) => (i === idx ? { ...c, ...patch } : c)))
  }

  async function handleSave() {
    setSaving(true)
    setMsg("")
    setErr("")
    try {
      const res = await api.put<{ configs: AlertCfg[] }>(`/api/v1/fields/${fieldId}/alert-config`, {
        restore_defaults: false,
        configs: configs.map((c) => ({
          alert_type: c.alert_type,
          enabled: c.enabled,
          threshold_min: c.threshold_min,
          threshold_max: c.threshold_max,
          threshold_unit: c.threshold_unit,
          severity: c.severity,
          confidence_min: c.confidence_min,
          cooldown_minutes: c.cooldown_minutes,
          hysteresis: c.hysteresis,
        })),
      })
      setConfigs(res.configs || [])
      setMsg("Alert thresholds saved.")
    } catch (e: any) {
      setErr(e?.message || "Invalid alert configuration.")
    } finally {
      setSaving(false)
    }
  }

  async function handleRestoreDefaults() {
    setSaving(true)
    setMsg("")
    setErr("")
    try {
      const res = await api.put<{ configs: AlertCfg[] }>(`/api/v1/fields/${fieldId}/alert-config`, {
        restore_defaults: true,
        configs: [],
      })
      setConfigs(res.configs || [])
      setMsg("Recommended crop defaults restored.")
    } finally {
      setSaving(false)
    }
  }

  async function handleEvaluateNow() {
    setEvaluating(true)
    setMsg("")
    setErr("")
    try {
      const res = await api.post<{ created_count: number; resolved_count: number }>(
        `/api/v1/fields/${fieldId}/alerts/evaluate`,
        {}
      )
      setMsg(`Evaluated: ${res.created_count} new alert(s), ${res.resolved_count} resolved.`)
    } finally {
      setEvaluating(false)
    }
  }

  return (
    <div className="v-card p-5 space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="font-semibold text-[16px] flex items-center gap-2">
          <BellRing size={17} className="text-[var(--accent)]" />
          <span>Field Alert Thresholds</span>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <button type="button" onClick={handleEvaluateNow} disabled={evaluating} className="v-btn-secondary py-1.5 px-3 text-[12.5px]">
            <Play size={13} />
            <span>{evaluating ? "Checking..." : "Evaluate Now"}</span>
          </button>
          <button type="button" onClick={handleRestoreDefaults} disabled={saving} className="v-btn-ghost py-1.5 px-2.5 text-[12.5px]">
            <RotateCcw size={13} />
            <span>Defaults</span>
          </button>
          <button type="button" onClick={handleSave} disabled={saving} className="v-btn-primary py-1.5 px-3.5 text-[12.5px]">
            {saving ? "Saving..." : "Save Thresholds"}
          </button>
        </div>
      </div>

      {msg && <div className="text-[12.5px] text-[var(--status-ok-text)]">{msg}</div>}
      {err && <div className="text-[12.5px] text-[var(--status-danger-text)]">{err}</div>}

      <div className="space-y-2.5">
        {configs.map((c, idx) => (
          <div key={c.alert_type} className="p-3.5 rounded-xl bg-[var(--bg-raised)] border border-[var(--border-hairline)] space-y-2.5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <label className="inline-flex items-center gap-2 font-semibold text-[13.5px] cursor-pointer">
                <input
                  type="checkbox"
                  checked={c.enabled}
                  onChange={(e) => updateItem(idx, { enabled: e.target.checked })}
                  className="w-4 h-4 accent-[var(--accent)]"
                />
                <span>{ALERT_LABELS[c.alert_type] || c.alert_type}</span>
                <span className="mono text-[11px] px-1.5 py-0.5 rounded bg-[var(--bg-card)] text-[var(--text-muted)]">
                  {c.threshold_unit}
                </span>
              </label>
              {c.updated_at && (
                <span className="text-[11px] mono text-[var(--text-muted)]">
                  v{c.version || 1} · {new Date(c.updated_at).toLocaleDateString()}
                </span>
              )}
            </div>

            <div className="grid grid-cols-2 sm:grid-cols-5 gap-2">
              {c.alert_type !== "moisture_high" && c.alert_type !== "heavy_rain_forecast" && c.alert_type !== "sensor_stale" && (
                <div>
                  <label className="block text-[11px] text-[var(--text-muted)] mb-0.5">Min ({c.threshold_unit})</label>
                  <input
                    type="number"
                    step="0.1"
                    value={c.threshold_min ?? ""}
                    onChange={(e) => updateItem(idx, { threshold_min: e.target.value === "" ? null : Number(e.target.value) })}
                    className="v-input py-1.5 text-[13px]"
                  />
                </div>
              )}
              {(c.alert_type === "moisture_high" || c.alert_type === "soil_ph_out_of_range" || c.alert_type === "heavy_rain_forecast" || c.alert_type === "sensor_stale") && (
                <div>
                  <label className="block text-[11px] text-[var(--text-muted)] mb-0.5">Max ({c.threshold_unit})</label>
                  <input
                    type="number"
                    step="0.1"
                    value={c.threshold_max ?? ""}
                    onChange={(e) => updateItem(idx, { threshold_max: e.target.value === "" ? null : Number(e.target.value) })}
                    className="v-input py-1.5 text-[13px]"
                  />
                </div>
              )}
              <div>
                <label className="block text-[11px] text-[var(--text-muted)] mb-0.5">Severity</label>
                <select
                  value={c.severity}
                  onChange={(e) => updateItem(idx, { severity: e.target.value })}
                  className="v-input py-1.5 text-[13px]"
                >
                  <option value="info">Info</option>
                  <option value="warning">Warning</option>
                  <option value="urgent">Urgent</option>
                  <option value="critical">Critical</option>
                </select>
              </div>
              <div>
                <label className="block text-[11px] text-[var(--text-muted)] mb-0.5">Cooldown (min)</label>
                <input
                  type="number"
                  min="5"
                  value={c.cooldown_minutes}
                  onChange={(e) => updateItem(idx, { cooldown_minutes: Number(e.target.value) || 60 })}
                  className="v-input py-1.5 text-[13px]"
                />
              </div>
              <div>
                <label className="block text-[11px] text-[var(--text-muted)] mb-0.5">Hysteresis</label>
                <input
                  type="number"
                  step="0.1"
                  min="0"
                  value={c.hysteresis}
                  onChange={(e) => updateItem(idx, { hysteresis: Number(e.target.value) || 0 })}
                  className="v-input py-1.5 text-[13px]"
                />
              </div>
            </div>
          </div>
        ))}
      </div>
    </div>
  )
}
