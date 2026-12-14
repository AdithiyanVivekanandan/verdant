"use client"

import React, { useCallback, useEffect, useState } from "react"
import Link from "next/link"
import { SpeakButton } from "@/components/SpeakButton"
import { AppShell } from "@/components/AppShell"
import { MoistureRangeBar } from "@/components/MoistureRangeBar"
import { SmartDailyBrief, BriefFieldCard } from "@/components/SmartDailyBrief"
import { RainMoistureChart, HistoryReadingPoint, HistoryWeatherPoint } from "@/components/RainMoistureChart"
import { StatusDonutChart, CropAreaPieChart } from "@/components/FarmPieCharts"
import { PageHeader } from "@/components/ui/PageHeader"
import { MetricCard } from "@/components/ui/MetricCard"
import { StatusBadge, mapFieldStatusToTone } from "@/components/ui/StatusBadge"
import { CardSkeleton, SkeletonBlock } from "@/components/ui/Skeleton"
import { EmptyState } from "@/components/ui/EmptyState"
import { ErrorState } from "@/components/ui/ErrorState"
import { useToast } from "@/components/ui/Toast"
import { useI18n } from "@/lib/i18n"
import { api } from "@/lib/api"
import {
  AlertTriangle,
  Droplets,
  Plus,
  RefreshCw,
  Sprout,
  CloudRain,
  FlaskConical,
  ArrowRight,
  MapPin,
  Clock3,
  Timer,
} from "lucide-react"

type ScheduleEntry = {
  id: number
  field_name: string
  status: string
  estimated_volume_litres: number | null
  estimated_depth_mm: number | null
  estimated_duration_minutes: number | null
  recommended_start_time: string | null
}

export default function HomePage() {
  const { lang, t } = useI18n()
  const toast = useToast()

  const [brief, setBrief] = useState<any>(null)
  const [summary, setSummary] = useState<any>(null)
  const [schedule, setSchedule] = useState<{ entries: ScheduleEntry[] } | null>(null)
  const [selectedFieldId, setSelectedFieldId] = useState<number | null>(null)
  const [history, setHistory] = useState<{ readings: HistoryReadingPoint[]; weather: HistoryWeatherPoint[] } | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState("")
  const [actingId, setActingId] = useState<number | null>(null)

  const [historyHours, setHistoryHours] = useState(120)
  const [historyError, setHistoryError] = useState("")
  const [historyLoading, setHistoryLoading] = useState(false)
  const [historyRevision, setHistoryRevision] = useState(0)

  const load = useCallback(async () => {
    setLoading(true)
    setError("")
    try {
      const [b, s, sc] = await Promise.all([
        api.get<any>("/api/v1/brief/today"),
        api.get<any>("/api/v1/dashboard/summary"),
        api.get<{ entries: ScheduleEntry[] }>("/api/v1/irrigation/schedule/today"),
      ])
      setBrief(b)
      setSummary(s)
      setSchedule(sc)

      const available = b.fields as BriefFieldCard[]
      setSelectedFieldId((previous) => available.some((field) => field.field_id === previous) ? previous : available[0]?.field_id ?? null)
      setHistoryRevision((revision) => revision + 1)
    } catch (err: any) {
      setError(err?.message || "Failed to load farm overview.")
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => { load() }, [load])

  useEffect(() => {
    if (selectedFieldId == null) return
    let active = true
    setHistory(null)
    setHistoryError("")
    setHistoryLoading(true)
    api.get<{ readings: HistoryReadingPoint[]; weather: HistoryWeatherPoint[] }>(
      `/api/v1/weather/history/${selectedFieldId}?hours=${historyHours}`,
    ).then((data) => {
      if (active) setHistory(data)
    }).catch((error: Error) => {
      if (active) setHistoryError(error.message)
    }).finally(() => {
      if (active) setHistoryLoading(false)
    })
    return () => { active = false }
  }, [selectedFieldId, historyHours, historyRevision])

  async function handleScheduleAction(id: number, action: "accept" | "skip") {
    setActingId(id)
    try {
      await api.post(`/api/v1/irrigation/schedule/${id}/${action}`, {})
      toast.success(t(action === "accept" ? "schedule.accepted" : "schedule.skipped"))
      await load()
    } catch {
      toast.error(t("schedule.updateError"))
    } finally {
      setActingId(null)
    }
  }

  const fields: BriefFieldCard[] = brief?.fields || []
  const activeChartField = fields.find((f) => f.field_id === selectedFieldId) || fields[0]
  const statusCounts = {
    healthy: summary?.status_counts?.healthy || 0,
    attention: summary?.status_counts?.needs_review || 0,
    critical: summary?.status_counts?.critical || 0,
    stale: summary?.status_counts?.stale || 0,
    noData: summary?.status_counts?.no_data || 0,
  }

  const number = new Intl.NumberFormat(`${lang}-IN`, { maximumFractionDigits: 1 })
  const headline = brief
    ? t(brief.attention_count > 0 ? "home.attentionSummary" : "home.healthySummary")
      .replace("{count}", number.format(brief.attention_count > 0 ? brief.attention_count : brief.healthy_count))
      .replace("{total}", number.format(brief.total_fields))
    : ""
  const clock = new Intl.DateTimeFormat(`${lang}-IN`, { hour: "numeric", minute: "2-digit", timeZone: "UTC" })

  return (
    <AppShell>
      <div className="space-y-6">
        <PageHeader
          title={t("home.title")}
          subtitle={headline || t("home.subtitle")}
          actions={
            <>
              <button type="button" onClick={load} className="v-btn-secondary min-h-[44px] text-[13px] py-2 px-3.5">
                <RefreshCw size={14} className={loading ? "animate-spin" : ""} />
                <span>{t("home.refresh")}</span>
              </button>
              <Link href="/fields/new" className="v-btn-primary min-h-[44px] text-[13px] py-2 px-4">
                <Plus size={15} />
                <span>{t("home.addField")}</span>
              </Link>
            </>
          }
        />

        {error && <ErrorState message={error} onRetry={load} retryLabel={t("common.retry")} />}

        {loading && !brief ? (
          <div className="space-y-4">
            <CardSkeleton lines={3} />
            <div className="grid grid-cols-2 lg:grid-cols-4 gap-3 sm:gap-4">
              {[1, 2, 3, 4].map((i) => (
                <div key={i} className="v-card p-4 space-y-2.5">
                  <SkeletonBlock className="h-3.5 w-1/2" />
                  <SkeletonBlock className="h-7 w-1/3" />
                  <SkeletonBlock className="h-3 w-2/3" />
                </div>
              ))}
            </div>
            <CardSkeleton lines={4} />
          </div>
        ) : !error && fields.length === 0 ? (
          <EmptyState
            icon={<MapPin size={22} />}
            title={t("home.noFields")}
            description={t("fields.registerFirst")}
            actionLabel={t("nav.registerField")}
            actionHref="/fields/new"
          />
        ) : (
          <>
            <SmartDailyBrief
              headline={headline}
              generatedAt={brief?.generated_at}
              fields={fields}
            />

            <div className="grid grid-cols-2 lg:grid-cols-4 gap-3 sm:gap-4">
              <MetricCard
                label={t("home.registeredFields")}
                value={summary?.total_fields ?? 0}
                sublabel={t("home.healthyCount").replace("{count}", number.format(brief?.healthy_count ?? 0))}
                icon={<Sprout size={15} />}
              />
              <MetricCard
                label={t("home.avgMoisture")}
                value={summary?.average_moisture == null ? "—" : `${summary.average_moisture}%`}
                sublabel={t("home.activeSensors")}
                icon={<Droplets size={15} />}
                tone="healthy"
              />
              <MetricCard
                label={t("home.needWater")}
                value={summary?.fields_requiring_attention ?? 0}
                sublabel={t("home.attentionTypes")}
                icon={<AlertTriangle size={15} />}
                tone={(summary?.fields_requiring_attention ?? 0) > 0 ? "warn" : "default"}
              />
              <MetricCard
                label={t("home.rainAverage")}
                value={summary?.average_rain_120h_mm == null ? "—" : `${summary.average_rain_120h_mm} mm`}
                sublabel={t("home.hours120")}
                icon={<CloudRain size={15} />}
                tone="info"
              />
            </div>

            {fields.length > 0 && (
              <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
                <div className="v-card p-5 lg:col-span-2 space-y-3">
                  <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-2">
                    <div>
                      <h2 className="text-[16px] font-semibold text-[var(--text-primary)]">{t("home.historyChart")} </h2>
                      <p className="text-[12.5px] text-[var(--text-muted)]">{t("home.observations")} </p>
                    </div>
                    <select aria-label={t("home.historyField")}
                      value={selectedFieldId ?? ""}
                      onChange={(e) => setSelectedFieldId(Number(e.target.value))}
                      className="v-input w-full sm:w-56 min-h-[40px] py-1.5 text-[13px] truncate"
                    >
                      {fields.map((f) => (
                        <option key={f.field_id} value={f.field_id}>
                          {f.field_name} ({t(`crop.${f.crop_type.toLowerCase()}`, f.crop_type)})
                        </option>
                      ))}
                    </select>
                  </div>
                  <select aria-label={t("home.historyRange")} className="v-input w-auto" value={historyHours}
                    onChange={(event) => setHistoryHours(Number(event.target.value))}>
                    <option value={24}>{t("home.day")}</option>
                    <option value={120}>{t("home.fiveDays")}</option>
                    <option value={336}>{t("home.fortnight")}</option>
                  </select>
                  {historyLoading ? <p role="status">{t("home.loadingHistory")}</p> : historyError ? (
                    <ErrorState message={historyError} onRetry={() => setHistoryRevision((revision) => revision + 1)} />
                  ) : history && (history.readings.length > 0 || history.weather.length > 0) ? (
                    <RainMoistureChart
                      readings={history.readings}
                      weather={history.weather}
                      thresholdLow={activeChartField?.threshold_low}
                      thresholdHigh={activeChartField?.threshold_high}
                      height={290}
                    />
                  ) : (
                    <div className="h-[290px] grid place-items-center text-[13px] text-[var(--text-muted)] bg-[var(--bg-raised)] rounded-xl">{t("home.noHistory")} </div>
                  )}
                </div>

                <div className="space-y-4">
                  <div className="v-card p-4">
                    <h3 className="text-[14px] font-semibold text-[var(--text-primary)] mb-1">{t("home.fieldHealth")} </h3>
                    <StatusDonutChart counts={statusCounts} height={175} />
                  </div>
                  <div className="v-card p-4">
                    <h3 className="text-[14px] font-semibold text-[var(--text-primary)] mb-1">{t("home.cropArea")} </h3>
                    <CropAreaPieChart
                      fields={fields}
                      height={175}
                    />
                  </div>
                </div>
              </div>
            )}

            {brief?.priority_actions?.length > 0 && (
              <div className="v-card p-5 space-y-3">
                <div className="flex items-center gap-2 font-semibold text-[16px]">
                  <AlertTriangle size={18} className="text-[var(--status-warn-text)] shrink-0" />
                  <span>{t("home.priorityActions")}</span>
                </div>
                <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                  {brief.priority_actions.map((act: any) => (
                    <div
                      key={act.field_id}
                      className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 p-4 rounded-xl bg-[var(--bg-raised)] border border-[var(--border-hairline)]"
                    >
                      <div className="min-w-0 space-y-0.5">
                        <div className="font-semibold text-[14.5px] text-[var(--text-primary)] truncate">
                          {act.field_name}{" "}
                          <span className="text-[12.5px] font-normal text-[var(--text-muted)]">
                            ({t(`crop.${act.crop_type.toLowerCase()}`, act.crop_type)})
                          </span>
                        </div>
                        <div className="text-[13px] text-[var(--text-secondary)]">{act.decision_label}</div>
                      </div>
                      <Link
                        href={`/fields/${act.field_id}`}
                        className="v-btn-primary text-[12.5px] min-h-[40px] px-3.5 shrink-0 justify-center sm:w-auto w-full"
                      >
                        <span>{t("home.openField")}</span>
                        <ArrowRight size={13} />
                      </Link>
                    </div>
                  ))}
                </div>
              </div>
            )}

            {schedule && (
              <div className="v-card p-5 space-y-3">
                <div className="flex items-center gap-2 font-semibold text-[16px]">
                  <Droplets size={18} className="text-[var(--accent)] shrink-0" />
                  <span>{t("home.todaySchedule")}</span>
                </div>
                <div className="space-y-2.5">
                  {schedule.entries.length === 0 && <p className="text-sm">{t("home.noSchedules")}</p>}
                  {schedule.entries.map((s) => (
                    <div
                      key={s.id}
                      className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 p-3.5 rounded-xl bg-[var(--bg-raised)] border border-[var(--border-hairline)]"
                    >
                      <div className="min-w-0">
                        <div className="font-semibold text-[14px]">
                          {s.field_name}
                          {s.estimated_volume_litres != null && ` · ${number.format(s.estimated_volume_litres)} ${t("schedule.litres")}`}
                          {s.estimated_depth_mm != null && ` (${number.format(s.estimated_depth_mm)} ${t("schedule.mm")})`}
                        </div>
                        <div className="flex flex-wrap items-center gap-3 text-sm text-[var(--text-secondary)]">
                          <span className="inline-flex items-center gap-1"><Clock3 size={14} aria-hidden />
                            {s.recommended_start_time
                              ? clock.format(new Date(`1970-01-01T${s.recommended_start_time}Z`))
                              : t("schedule.noTime")}
                          </span>
                          <span className="inline-flex items-center gap-1"><Timer size={14} aria-hidden />
                            {s.estimated_duration_minutes == null
                              ? t("schedule.noDuration")
                              : `${number.format(s.estimated_duration_minutes)} ${t("schedule.minutes")}`}
                          </span>
                          <span>{t(`schedule.status.${s.status}`, s.status)}</span>
                        </div>
                        <SpeakButton key={lang} source={{ kind: "schedule", id: s.id }} />
                      </div>
                      {s.status === "pending" && (
                        <div className="flex items-center gap-2 shrink-0">
                          <button
                            type="button"
                            disabled={actingId === s.id}
                            onClick={() => handleScheduleAction(s.id, "accept")}
                            className="v-btn-primary min-h-[40px] px-3.5 text-[12.5px]"
                          >
                            {t("home.accept")}
                          </button>
                          <button
                            type="button"
                            disabled={actingId === s.id}
                            onClick={() => handleScheduleAction(s.id, "skip")}
                            className="v-btn-secondary min-h-[40px] px-3.5 text-[12.5px]"
                          >
                            {t("home.skip")}
                          </button>
                        </div>
                      )}
                    </div>
                  ))}
                </div>
              </div>
            )}

            <div className="v-card p-5 space-y-4">
              <div className="flex items-center justify-between gap-2">
                <div className="flex items-center gap-2 font-semibold text-[16px]">
                  <Sprout size={18} className="text-[var(--accent)] shrink-0" />
                  <span>{t("home.allFields")}</span>
                </div>
                <Link href="/fields" className="text-[13px] font-semibold text-[var(--accent)] hover:underline">{t("home.manageFields")} </Link>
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
                          {t(`crop.${f.crop_type.toLowerCase()}`, f.crop_type)} · {f.current_moisture_pct != null ? `${f.current_moisture_pct}% moisture` : t("home.noReading")}
                        </div>
                      </div>
                      <StatusBadge tone={mapFieldStatusToTone(f.requires_attention ? "attention" : f.status_code)}>
                        {t(`field.status.${f.status_code}`, f.status_code)}
                      </StatusBadge>
                    </div>

                    <MoistureRangeBar
                      moisture={f.current_moisture_pct}
                      low={f.threshold_low}
                      high={f.threshold_high}
                    />

                    <div className="flex flex-wrap items-center gap-2 text-[11.5px] text-[var(--text-secondary)] pt-1">
                      <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded bg-[var(--bg-raised)] border border-[var(--border-hairline)]">
                        <Sprout size={12} className="text-[var(--status-healthy)]" />
                        {f.growth_stage}{f.growth_stage_info?.progress_pct != null ? ` (${f.growth_stage_info.progress_pct}%)` : ""}
                      </span>
                      <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded bg-[var(--bg-raised)] border border-[var(--border-hairline)] mono">
                        <FlaskConical size={12} className="text-[var(--accent)]" />
                        pH {f.soil_ph ?? "—"}
                      </span>
                      <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded bg-[#EDF5FA] text-[#0284C7] border border-[#0284C7]/20 mono">
                        <CloudRain size={12} />
                        {f.rain_128h_mm == null ? t("home.noRain") : `${f.rain_128h_mm} mm`}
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
