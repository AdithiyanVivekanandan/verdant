"use client"

import React, { useEffect, useMemo, useState } from "react"
import type * as echarts from "echarts"
import { useI18n } from "@/lib/i18n"
import { AppShell } from "@/components/AppShell"
import { EChartBox } from "@/components/EChartBox"
import { api, getAuthToken } from "@/lib/api"
import { Cpu, Droplets, FileSpreadsheet, FileText } from "lucide-react"
import type { FieldOption, ReportSummary, ServingModel } from "@/lib/farmData"

type WeeklyUsage = {
  series: { date: string; litres: number }[]
  unmeasured: { date: string; events: number }[]
}

export default function ReportsPage() {
  const { lang, t } = useI18n()
  const [fieldOptions, setFieldOptions] = useState<FieldOption[]>([])
  const [weekly, setWeekly] = useState<WeeklyUsage | null>(null)
  const [weeklyError, setWeeklyError] = useState(false)
  const [report, setReport] = useState<ReportSummary | null>(null)
  const [model, setModel] = useState<ServingModel | null>(null)
  const [fieldError, setFieldError] = useState("")
  const [reportError, setReportError] = useState("")
  const [loading, setLoading] = useState(true)
  const [refresh, setRefresh] = useState(0)
  const [selectedFieldId, setSelectedFieldId] = useState<string>("farm")
  const [startDate, setStartDate] = useState<string>(() => {
    const d = new Date(Date.now() - 30 * 86400_000)
    return d.toISOString().slice(0, 10)
  })
  const [endDate, setEndDate] = useState<string>(() => new Date().toISOString().slice(0, 10))
  const [downloading, setDownloading] = useState<string>("")
  const [downloadError, setDownloadError] = useState<string>("")

  const validDates = Boolean(startDate && endDate && startDate <= endDate)
  const range = useMemo(() => new URLSearchParams({
    start_date: `${startDate}T00:00:00Z`,
    end_date: `${endDate}T23:59:59.999999Z`,
  }), [startDate, endDate])

  useEffect(() => {
    let active = true
    api.get<FieldOption[]>("/api/v1/fields/").then((options) => {
      if (!active) return
      setFieldError("")
      setFieldOptions(options)
      setSelectedFieldId((id) => id === "farm" || options.some((field) => String(field.id) === id) ? id : "farm")
    }).catch((error: Error) => {
      if (active) setFieldError(error.message)
    })
    api.get<ServingModel>("/api/v1/ml/models/status").then((status) => {
      if (active) setModel(status)
    }).catch(() => {
      if (active) setModel(null)
    })
    return () => { active = false }
  }, [refresh])

  useEffect(() => {
    let active = true
    setReport(null)
    setReportError("")
    setLoading(validDates)
    if (!validDates) return
    const query = new URLSearchParams(range)
    if (selectedFieldId !== "farm") query.set("field_id", selectedFieldId)
    api.get<ReportSummary>(`/api/v1/reports/summary?${query}`).then((result) => {
      if (active) setReport(result)
    }).catch((error: Error) => {
      if (active) setReportError(error.message)
    }).finally(() => {
      if (active) setLoading(false)
    })
    return () => { active = false }
  }, [range, selectedFieldId, validDates, refresh])

  useEffect(() => {
    const controller = new AbortController()
    setWeekly(null)
    setWeeklyError(false)
    const filter = selectedFieldId === "farm" ? "" : `&field_id=${selectedFieldId}`
    api.get<WeeklyUsage>(`/api/v1/analytics/water-usage/trends?days=7${filter}`, {
      signal: controller.signal,
    }).then(setWeekly).catch(() => {
      if (!controller.signal.aborted) setWeeklyError(true)
    })
    return () => controller.abort()
  }, [selectedFieldId, refresh])

  const weeklyDays = Array.from(new Set([
    ...weekly?.series.map((point) => point.date) ?? [],
    ...weekly?.unmeasured.map((point) => point.date) ?? [],
  ])).sort()
  const dayLabels = weeklyDays.map((date) =>
    new Intl.DateTimeFormat(`${lang}-IN`, { day: "numeric", month: "short", timeZone: "UTC" })
      .format(new Date(date)))
  const volumes = new Map(weekly?.series.map(({ date, litres }) => [date, litres]))
  const unknown = new Map(weekly?.unmeasured.map(({ date, events }) => [date, events]))

  const chartOption = useMemo<echarts.EChartsCoreOption>(() => ({
    tooltip: { trigger: "axis" },
    legend: { top: 0 },
    grid: { left: 48, right: 48, top: 38, bottom: 42 },
    xAxis: { type: "category", data: report?.fields.map((field) => field.field_name) ?? [] },
    yAxis: [{ type: "value", name: t("reports.moistureAxis"), min: 0, max: 100 }, { type: "value", name: t("common.soilPh"), min: 0, max: 14 }],
    series: [
      { name: t("reports.meanMoisture"), type: "bar", data: report?.fields.map((field) => field.moisture_avg_pct), itemStyle: { color: "#184E3B" } },
      { name: t("reports.latestPh"), type: "scatter", yAxisIndex: 1, data: report?.fields.map((field) => field.soil_ph), itemStyle: { color: "#B45309" } },
    ],
  }), [report, t])

  const waterOption = useMemo<echarts.EChartsCoreOption>(() => ({
    tooltip: { trigger: "item", formatter: "{b}: {c} L ({d}%)" },
    series: [{ type: "pie", radius: ["45%", "74%"], data: report?.fields
      .filter((field) => field.measured_litres !== null && field.measured_litres > 0)
      .map((field) => ({ name: field.field_name, value: field.measured_litres })) }],
  }), [report])

  async function handleDownloadReport(format: "pdf" | "csv") {
    setDownloading(format)
    setDownloadError("")
    try {
      const base =
        selectedFieldId === "farm"
          ? "/api/v1/reports/farm/export"
          : `/api/v1/reports/fields/${selectedFieldId}/export`
      const qs = new URLSearchParams(range)
      qs.set("format", format)
      const token = getAuthToken()
      const res = await fetch(`${base}?${qs.toString()}`, {
        headers: token ? { Authorization: `Bearer ${token}` } : {},
      })
      if (!res.ok) {
        const txt = await res.text().catch(() => "Download failed")
        throw new Error(txt)
      }
      const blob = await res.blob()
      const url = URL.createObjectURL(blob)
      const a = document.createElement("a")
      a.href = url
      a.download =
        selectedFieldId === "farm"
          ? `verdant-farm-report.${format}`
          : `verdant-field-${selectedFieldId}-report.${format}`
      document.body.appendChild(a)
      a.click()
      a.remove()
      URL.revokeObjectURL(url)
    } catch (e: any) {
      setDownloadError(e?.message || t("reports.downloadError"))
    } finally {
      setDownloading("")
    }
  }

  return (
    <AppShell>
      <div className="space-y-6">
        <div className="flex flex-col lg:flex-row lg:items-end justify-between gap-4">
          <div>
            <h1 className="font-editorial text-[26px] font-semibold">{t("reports.title")}</h1>
            <p className="text-[13.5px] text-[var(--text-secondary)]">{t("reports.subtitle")} </p>
          </div>
          <div className="v-card p-3.5 flex flex-wrap items-center gap-2.5">
            <select
              value={selectedFieldId}
              onChange={(e) => setSelectedFieldId(e.target.value)}
              className="v-input min-h-11 py-1.5 text-[13px] w-auto"
              aria-label={t("reports.scope")}
            >
              <option value="farm">{t("reports.farm")}</option>
              {fieldOptions.map((f) => (
                <option key={f.id} value={String(f.id)}>
                  {f.field_name}
                </option>
              ))}
            </select>
            <input type="date" value={startDate} onChange={(e) => setStartDate(e.target.value)} className="v-input min-h-11 py-1.5 text-[13px] w-auto" aria-label={t("common.startDate")} />
            <input type="date" value={endDate} onChange={(e) => setEndDate(e.target.value)} className="v-input min-h-11 py-1.5 text-[13px] w-auto" aria-label={t("common.endDate")} />
            <button
              type="button"
              onClick={() => handleDownloadReport("pdf")}
              disabled={downloading !== "" || !validDates || loading || !report?.fields.length}
              className="v-btn-primary min-h-11 py-1.5 px-3 text-[13px] inline-flex items-center gap-1.5"
            >
              <FileText size={14} />
              <span>{downloading === "pdf" ? "Generating..." : t("reports.pdf")}</span>
            </button>
            <button
              type="button"
              onClick={() => handleDownloadReport("csv")}
              disabled={downloading !== "" || !validDates || loading || !report?.fields.length}
              className="v-btn-secondary min-h-11 py-1.5 px-3 text-[13px] inline-flex items-center gap-1.5"
            >
              <FileSpreadsheet size={14} />
              <span>{downloading === "csv" ? "Generating..." : t("reports.csv")}</span>
            </button>
          </div>
        </div>
        {downloadError && <div className="text-[13px] text-[var(--status-danger-text)]">{downloadError}</div>}

        <button type="button" className="v-btn-secondary min-h-11" onClick={() => setRefresh((value) => value + 1)}>{t("common.refresh")}</button>
        {fieldError && <p role="alert">{t("common.fieldError")} {fieldError}</p>}
        {reportError && <p role="alert">{reportError}</p>}
        {!validDates && <p role="alert">{t("reports.dateError")}</p>}
        {loading && <p role="status">{t("reports.loading")}</p>}
        {report && report.fields.length === 0 && <p>{t("common.noFields")}</p>}
        <section aria-labelledby="weekly-irrigation" className="v-card p-5 space-y-3">
          <h2 id="weekly-irrigation" className="text-base font-semibold">{t("reports.weekly")}</h2>
          {weeklyError ? <p role="alert">{t("reports.weeklyError")}</p>
            : weekly === null ? <p role="status">{t("reports.loading")}</p>
            : weeklyDays.length === 0 ? <p>{t("reports.weeklyEmpty")}</p>
            : <>
              {weekly.series.length > 0 && (
                <EChartBox
                  height={210}
                  description={t("reports.weeklyMeasured")}
                  option={{
                    tooltip: { trigger: "axis" },
                    grid: { left: 52, right: 14, top: 28, bottom: 28 },
                    xAxis: { type: "category", data: dayLabels },
                    yAxis: { type: "value", name: t("schedule.litres"), min: 0 },
                    series: [{ name: t("reports.weeklyMeasured"), type: "bar",
                      data: weeklyDays.map((day) => volumes.get(day) ?? null),
                      itemStyle: { color: "#386b55" } }],
                  }}
                />
              )}
              <ul className="divide-y divide-[var(--border-hairline)] text-sm">
                {weeklyDays.map((day, index) => (
                  <li key={day} className="flex flex-wrap justify-between gap-2 py-2">
                    <time dateTime={day}>{dayLabels[index]}</time>
                    <span>{volumes.has(day) && `${volumes.get(day)?.toLocaleString(`${lang}-IN`)} ${t("schedule.litres")}`}
                      {(unknown.get(day) ?? 0) > 0 && ` · ${unknown.get(day)} ${t("reports.noVolume")}`}
                    </span>
                  </li>
                ))}
              </ul>
            </>}
        </section>
        {report && report.fields.length > 0 && (
          <>
            <p className="text-[12px] text-[var(--text-muted)]">{t("reports.updated")} {new Date(report.generated_at).toLocaleString(`${lang}-IN`)}</p>
            <div className="grid grid-cols-2 gap-3">
              <div className="v-card p-4">
                <div className="flex items-center gap-1.5 text-[12px] text-[var(--text-muted)]">
                  <Droplets size={14} /> {t("reports.measured")} </div>
                <div className="text-[24px] font-semibold mono mt-1">
                  {report.measured_litres === null ? t("common.unavailable") : `${report.measured_litres.toLocaleString(`${lang}-IN`)} L`}
                </div>
                <div className="text-[12px]">{report.measured_events} {t("reports.measuredEvents")} {report.events_with_unknown_volume} {t("reports.noVolume")}</div>
              </div>
              <div className="v-card p-4">
                <div className="flex items-center gap-1.5 text-[12px] text-[var(--text-muted)]"><Cpu size={14} /> {t("reports.model")}</div>
                <div className="font-semibold mt-1">{model?.model_name ?? t("common.unavailable")} {model?.model_version}</div>
                <div className="text-[12px] capitalize">{model?.status}</div>
              </div>
            </div>
            <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
              <div className="v-card p-5 lg:col-span-2">
                <h2 className="text-[16px] font-semibold">{t("reports.soil")}</h2>
                {report.fields.some((field) => field.moisture_avg_pct !== null || field.soil_ph !== null)
                  ? <EChartBox option={chartOption} height={280} description={t("reports.soil")} />
                  : <p>{t("reports.soilEmpty")}</p>}
              </div>
              <div className="v-card p-5">
                <h2 className="text-[16px] font-semibold">{t("reports.waterByField")}</h2>
                {(report.measured_litres ?? 0) > 0
                  ? <EChartBox option={waterOption} height={260} description={t("reports.waterByField")} />
                  : <p>{t("reports.waterEmpty")}</p>}
              </div>
            </div>
          </>
        )}
      </div>
    </AppShell>
  )
}
