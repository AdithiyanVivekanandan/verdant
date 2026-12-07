"use client"

import React, { useCallback, useEffect, useState } from "react"
import Link from "next/link"
import { AppShell } from "@/components/AppShell"
import { MoistureRangeBar } from "@/components/MoistureRangeBar"
import { SmartDailyBrief, BriefFieldCard } from "@/components/SmartDailyBrief"
import { RainMoistureChart, HistoryReadingPoint, HistoryWeatherPoint } from "@/components/RainMoistureChart"
import { StatusDonutChart, CropAreaPieChart } from "@/components/FarmPieCharts"
import { api } from "@/lib/api"
import {
  AlertTriangle,
  CheckCircle2,
  Droplets,
  Plus,
  RefreshCw,
  Sprout,
  CloudRain,
  FlaskConical,
} from "lucide-react"

export default function HomePage() {
  const [brief, setBrief] = useState<any>(null)
  const [summary, setSummary] = useState<any>(null)
  const [schedule, setSchedule] = useState<any>(null)
  const [selectedFieldId, setSelectedFieldId] = useState<number | null>(null)
  const [history, setHistory] = useState<{ readings: HistoryReadingPoint[]; weather: HistoryWeatherPoint[] } | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState("")

  const loadHistory = useCallback(async (fieldId: number) => {
    try {
      const h = await api.get<{ readings: HistoryReadingPoint[]; weather: HistoryWeatherPoint[] }>(
        `/api/v1/weather/history/${fieldId}?hours=120`
      )
      setHistory(h)
    } catch {
      setHistory(null)
    }
  }, [])

  const load = useCallback(async () => {
    setLoading(true)
    setError("")
    try {
      const [b, s, sc] = await Promise.all([
        api.get<any>("/api/v1/brief/today"),
        api.get<any>("/api/v1/dashboard/summary"),
        api.get<any>("/api/v1/irrigation/schedule/today"),
      ])
      setBrief(b)
      setSummary(s)
      setSchedule(sc)

      const firstId = b?.fields?.[0]?.field_id ?? null
      if (firstId) {
        setSelectedFieldId((prev) => prev ?? firstId)
        await loadHistory(firstId)
      }
    } catch (err: any) {
      setError(err?.message || "Failed to load farm overview.")
    } finally {
      setLoading(false)
    }
  }, [loadHistory])

  useEffect(() => {
    load()
  }, [load])

  useEffect(() => {
    if (selectedFieldId) {
      loadHistory(selectedFieldId)
    }
  }, [selectedFieldId, loadHistory])

  async function handleScheduleAction(id: number, action: "accept" | "skip") {
    await api.post(`/api/v1/irrigation/schedule/${id}/${action}`, {})
    load()
  }

  const fields: BriefFieldCard[] = brief?.fields || []
  const activeChartField = fields.find((f) => f.field_id === selectedFieldId) || fields[0]
  const totalRain128h = fields.reduce((acc, f) => acc + Number(f.rain_128h_mm || 0), 0)
  const avgRain128h = fields.length > 0 ? (totalRain128h / fields.length).toFixed(1) : "0.0"

  const statusCounts = {
    healthy: summary?.status_counts?.healthy || 0,
    attention: summary?.status_counts?.needs_review || 0,
    critical: summary?.status_counts?.critical || 0,
    stale: summary?.status_counts?.stale || 0,
  }

  return (
    <AppShell>
      <div className="space-y-6">
        {/* Page Header */}
        <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
          <div>
            <h1 className="font-editorial text-[28px] font-semibold tracking-tight">Farm Today</h1>
            <p className="text-[14px] text-[var(--text-secondary)] mt-0.5">
              {brief?.headline || "Daily farm-wide irrigation, soil pH, growth stage & weather intelligence"}
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <button type="button" onClick={load} className="v-btn-secondary text-[13px] py-2 px-3">
              <RefreshCw size={14} />
              <span>Refresh</span>
            </button>
            <Link href="/fields/new" className="v-btn-primary text-[13px] py-2 px-3.5">
              <Plus size={15} />
              <span>Add Field</span>
            </Link>
          </div>
        </div>

        {error && (
          <div className="rounded-xl bg-[var(--status-danger-bg)] text-[var(--status-danger-text)] p-3.5 text-[13.5px] border border-[var(--border-hairline)]">
            {error}
          </div>
        )}

        {loading && !brief ? (
          <div className="space-y-4">
            <div className="v-card p-5 h-36 bg-[var(--bg-raised)]" />
            <div className="grid grid-cols-2 md:grid-cols-4 gap-4">
              {[1, 2, 3, 4].map((i) => (
                <div key={i} className="v-card p-4 h-20 bg-[var(--bg-raised)]" />
              ))}
            </div>
          </div>
        ) : (
          <>
            {/* Real-Time Smart Daily Brief (Collapsed = Priority Field, Expanded = All Fields) */}
            <SmartDailyBrief
              headline={brief?.headline || ""}
              generatedAt={brief?.generated_at}
              fields={fields}
            />

            {/* KPI Strip */}
            <div className="grid grid-cols-2 lg:grid-cols-4 gap-3 sm:gap-4">
              <div className="v-card p-4">
                <div className="text-[12px] font-medium text-[var(--text-muted)]">Registered Fields</div>
                <div className="text-[26px] font-semibold mono mt-1 text-[var(--text-primary)]">
                  {summary?.total_fields ?? 0}
                </div>
                <div className="text-[12px] text-[var(--text-secondary)] mt-0.5">
                  {brief?.healthy_count ?? 0} healthy today
                </div>
              </div>
              <div className="v-card p-4">
                <div className="text-[12px] font-medium text-[var(--text-muted)]">Average Moisture</div>
                <div className="text-[26px] font-semibold mono mt-1 text-[var(--accent)]">
                  {summary?.average_moisture ?? 0}%
                </div>
                <div className="text-[12px] text-[var(--text-secondary)] mt-0.5">Across active sensors</div>
              </div>
              <div className="v-card p-4">
                <div className="text-[12px] font-medium text-[var(--text-muted)]">Need Attention</div>
                <div className="text-[26px] font-semibold mono mt-1 text-[var(--status-warn-text)]">
                  {summary?.fields_requiring_attention ?? 0}
                </div>
                <div className="text-[12px] text-[var(--text-secondary)] mt-0.5">Moisture, pH or leaf alert</div>
              </div>
              <div className="v-card p-4">
                <div className="text-[12px] font-medium text-[var(--text-muted)]">5-Day Avg Rainfall</div>
                <div className="text-[26px] font-semibold mono mt-1 text-[#0284C7]">
                  {avgRain128h} mm
                </div>
                <div className="text-[12px] text-[var(--text-secondary)] mt-0.5">Past 120 hours</div>
              </div>
            </div>

            {/* Main ECharts Section: 128h Moisture & Bright Rain Range + Farm Pie Charts */}
            {fields.length > 0 && (
              <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
                <div className="v-card p-5 lg:col-span-2 space-y-3">
                  <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-2">
                    <div>
                      <h2 className="text-[16px] font-semibold text-[var(--text-primary)]">
                        5-Day Moisture & Rainfall
                      </h2>
                      <p className="text-[12.5px] text-[var(--text-muted)]">
                        Past 120 hours · Blue bands show rain
                      </p>
                    </div>
                    <select
                      value={selectedFieldId ?? ""}
                      onChange={(e) => setSelectedFieldId(Number(e.target.value))}
                      className="v-input w-full sm:w-56 py-1.5 text-[13px]"
                    >
                      {fields.map((f) => (
                        <option key={f.field_id} value={f.field_id}>
                          {f.field_name} ({f.crop_type})
                        </option>
                      ))}
                    </select>
                  </div>
                  {history && (history.readings.length > 0 || history.weather.length > 0) ? (
                    <RainMoistureChart
                      readings={history.readings}
                      weather={history.weather}
                      thresholdLow={activeChartField?.threshold_low ?? 28}
                      thresholdHigh={activeChartField?.threshold_high ?? 46}
                      height={290}
                    />
                  ) : (
                    <div className="h-[290px] grid place-items-center text-[13px] text-[var(--text-muted)] bg-[var(--bg-raised)] rounded-xl">
                      No readings recorded in the past 5 days.
                    </div>
                  )}
                </div>

                <div className="space-y-4">
                  <div className="v-card p-4">
                    <h3 className="text-[14px] font-semibold text-[var(--text-primary)] mb-1">
                      Field Health Breakdown
                    </h3>
                    <StatusDonutChart counts={statusCounts} height={175} />
                  </div>
                  <div className="v-card p-4">
                    <h3 className="text-[14px] font-semibold text-[var(--text-primary)] mb-1">
                      Crop Area Share (Acres)
                    </h3>
                    <CropAreaPieChart
                      fields={fields.map((f: any) => ({
                        crop_type: f.crop_type,
                        area_acres: f.area_acres || 1,
                      }))}
                      height={175}
                    />
                  </div>
                </div>
              </div>
            )}

            {/* Priority Actions (Aligned consistently across mobile & desktop) */}
            {brief?.priority_actions?.length > 0 && (
              <div className="v-card p-5 space-y-3">
                <div className="flex items-center gap-2 font-semibold text-[16px]">
                  <AlertTriangle size={18} className="text-[var(--status-warn-text)] shrink-0" />
                  <span>Priority Actions</span>
                </div>
                <div className="space-y-2.5">
                  {brief.priority_actions.map((act: any) => (
                    <div
                      key={act.field_id}
                      className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 p-3.5 rounded-xl bg-[var(--bg-raised)] border border-[var(--border-hairline)]"
                    >
                      <div className="min-w-0 space-y-0.5">
                        <div className="font-semibold text-[14.5px] text-[var(--text-primary)] truncate">
                          {act.field_name}{" "}
                          <span className="text-[12.5px] font-normal text-[var(--text-muted)]">
                            ({act.crop_type})
                          </span>
                        </div>
                        <div className="text-[13px] text-[var(--text-secondary)]">{act.decision_label}</div>
                      </div>
                      <Link
                        href={`/fields/${act.field_id}`}
                        className="v-btn-primary text-[12.5px] py-2 px-3.5 shrink-0 self-start sm:self-center"
                      >
                        Open Field
                      </Link>
                    </div>
                  ))}
                </div>
              </div>
            )}

            {/* Today's Irrigation Schedule */}
            {schedule?.schedules?.length > 0 && (
              <div className="v-card p-5 space-y-3">
                <div className="flex items-center gap-2 font-semibold text-[16px]">
                  <Droplets size={18} className="text-[var(--accent)] shrink-0" />
                  <span>Today&apos;s Irrigation Schedule</span>
                </div>
                <div className="space-y-2.5">
                  {schedule.schedules.map((s: any) => (
                    <div
                      key={s.id}
                      className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 p-3.5 rounded-xl bg-[var(--bg-raised)] border border-[var(--border-hairline)]"
                    >
                      <div>
                        <div className="font-semibold text-[14px]">
                          {s.field_name} · {Math.round(s.estimated_volume_litres)} L ({s.estimated_depth_mm} mm)
                        </div>
                        <div className="text-[12.5px] text-[var(--text-secondary)]">
                          Status: <span className="font-semibold capitalize">{s.status}</span>
                        </div>
                      </div>
                      {s.status === "pending" && (
                        <div className="flex items-center gap-2 shrink-0">
                          <button
                            type="button"
                            onClick={() => handleScheduleAction(s.id, "accept")}
                            className="v-btn-primary py-1.5 px-3 text-[12.5px]"
                          >
                            Accept
                          </button>
                          <button
                            type="button"
                            onClick={() => handleScheduleAction(s.id, "skip")}
                            className="v-btn-secondary py-1.5 px-3 text-[12.5px]"
                          >
                            Skip
                          </button>
                        </div>
                      )}
                    </div>
                  ))}
                </div>
              </div>
            )}

            {/* All Fields Overview */}
            <div className="v-card p-5 space-y-4">
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-2 font-semibold text-[16px]">
                  <Sprout size={18} className="text-[var(--accent)] shrink-0" />
                  <span>All Fields Overview</span>
                </div>
                <Link href="/fields" className="text-[13px] font-semibold text-[var(--accent)] hover:underline">
                  Manage fields
                </Link>
              </div>
              <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                {fields.map((f: any) => (
                  <Link
                    key={f.field_id}
                    href={`/fields/${f.field_id}`}
                    className="block p-4 rounded-xl border border-[var(--border-hairline)] hover:border-[var(--accent)] bg-[var(--bg-card)] transition-colors space-y-3"
                  >
                    <div className="flex items-start justify-between gap-2">
                      <div className="min-w-0">
                        <div className="font-semibold text-[15px] text-[var(--text-primary)] truncate">
                          {f.field_name}
                        </div>
                        <div className="text-[12.5px] text-[var(--text-secondary)]">
                          {f.crop_type} · {f.current_moisture_pct != null ? `${f.current_moisture_pct}% moisture` : "No reading"}
                        </div>
                      </div>
                      <span
                        className={`inline-flex items-center gap-1 text-[11.5px] font-semibold px-2 py-0.5 rounded-md shrink-0 ${
                          f.requires_attention
                            ? "bg-[var(--status-warn-bg)] text-[var(--status-warn-text)]"
                            : "bg-[var(--status-ok-bg)] text-[var(--status-ok-text)]"
                        }`}
                      >
                        {f.requires_attention ? <AlertTriangle size={12} /> : <CheckCircle2 size={12} />}
                        <span>{f.status_code}</span>
                      </span>
                    </div>

                    <MoistureRangeBar
                      moisture={f.current_moisture_pct}
                      low={f.threshold_low}
                      high={f.threshold_high}
                    />

                    {/* Soil pH, Growth Stage & Rain Telemetry Pills */}
                    <div className="flex flex-wrap items-center gap-2 text-[11.5px] text-[var(--text-secondary)] pt-1">
                      <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded bg-[var(--bg-raised)] border border-[var(--border-hairline)]">
                        <Sprout size={12} className="text-[var(--status-healthy)]" />
                        {f.growth_stage} ({f.growth_stage_info?.progress_pct ?? 0}%)
                      </span>
                      <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded bg-[var(--bg-raised)] border border-[var(--border-hairline)] mono">
                        <FlaskConical size={12} className="text-[var(--accent)]" />
                        pH {f.soil_ph ?? "—"}
                      </span>
                      <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded bg-[#EDF5FA] text-[#0284C7] border border-[#0284C7]/20 mono">
                        <CloudRain size={12} />
                        {f.rain_128h_mm ?? 0} mm
                      </span>
                    </div>
                  </Link>
                ))}
              </div>
            </div>
          </>
        )}
      </div>
    </AppShell>
  )
}
