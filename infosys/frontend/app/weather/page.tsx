"use client"

import React, { useCallback, useEffect, useMemo, useState } from "react"
import type * as echarts from "echarts"
import { AppShell } from "@/components/AppShell"
import { EChartBox } from "@/components/EChartBox"
import { RainMoistureChart, HistoryReadingPoint, HistoryWeatherPoint } from "@/components/RainMoistureChart"
import { PageHeader } from "@/components/ui/PageHeader"
import { MetricCard } from "@/components/ui/MetricCard"
import { CardSkeleton } from "@/components/ui/Skeleton"
import { ErrorState } from "@/components/ui/ErrorState"
import { useI18n } from "@/lib/i18n"
import { api } from "@/lib/api"
import type { FieldOption } from "@/lib/farmData"
import { Cloud, CloudRain, Droplets, Sun, Thermometer, Wind } from "lucide-react"

function weatherIcon(conditions?: string) {
  if (!conditions) return null
  const c = conditions.toLowerCase()
  if (c.includes("rain") || c.includes("shower") || c.includes("storm")) {
    return <CloudRain size={18} className="text-[#0284C7]" />
  }
  if (c.includes("cloud") || c.includes("mist") || c.includes("overcast")) {
    return <Cloud size={18} className="text-[var(--text-secondary)]" />
  }
  return <Sun size={18} className="text-[#D97706]" />
}

export default function WeatherPage() {
  const { t } = useI18n()
  const [fields, setFields] = useState<FieldOption[]>([])
  const [selectedId, setSelectedId] = useState("")
  const [hours, setHours] = useState(120)
  const [refresh, setRefresh] = useState(0)
  const [weatherError, setWeatherError] = useState("")
  const [current, setCurrent] = useState<any>(null)
  const [forecast, setForecast] = useState<any>(null)
  const [history, setHistory] = useState<{ readings: HistoryReadingPoint[]; weather: HistoryWeatherPoint[]; rainfall_total_mm: number | null; weather_counts: { rainy: number; humid: number; dry: number } } | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState("")

  const loadFields = useCallback(async () => {
    setError("")
    try {
      const f = await api.get<FieldOption[]>("/api/v1/fields/")
      setFields(f)
      setSelectedId((previous) => f.some((field) => String(field.id) === previous) ? previous : f[0] ? String(f[0].id) : "")
      if (!f.length) setLoading(false)
    } catch (err: any) {
      setError(err?.message || "Failed to load fields for weather.")
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    loadFields()
  }, [loadFields])

  useEffect(() => {
    if (!selectedId) return
    let active = true
    setLoading(true)
    setWeatherError("")
    setCurrent(null)
    setForecast(null)
    setHistory(null)
    Promise.allSettled([
      api.get(`/api/v1/weather/current/${selectedId}`),
      api.get(`/api/v1/weather/forecast/${selectedId}`),
      api.get<NonNullable<typeof history>>(`/api/v1/weather/history/${selectedId}?hours=${hours}`),
    ]).then(([conditions, outlook, records]) => {
      if (!active) return
      if (conditions.status === "fulfilled") setCurrent(conditions.value)
      if (outlook.status === "fulfilled") setForecast(outlook.value)
      if (records.status === "fulfilled") setHistory(records.value)
      const failures = [[conditions, "Current conditions"], [outlook, "Forecast"], [records, "History"]] as const
      const failed = failures.filter(([result]) => result.status === "rejected").map(([, label]) => label)
      if (failed.length) setWeatherError(`${failed.join(", ")} could not be loaded.`)
      setLoading(false)
    })
    return () => { active = false }
  }, [selectedId, hours, refresh])

  const forecastChartOption = useMemo<echarts.EChartsCoreOption>(() => {
    const days = forecast?.forecast || []
    return {
      tooltip: { trigger: "axis" },
      legend: { top: 0, right: 0, textStyle: { color: "#707873", fontSize: 11.5 } },
      grid: { left: 42, right: 42, top: 36, bottom: 26 },
      xAxis: {
        type: "category",
        data: days.map((d: any) => d.date),
        axisLabel: { color: "#707873", fontSize: 11 },
      },
      yAxis: [
        {
          type: "value",
          name: "Rain %",
          min: 0,
          max: 100,
          axisLabel: { color: "#0284C7", formatter: "{value}%" },
          splitLine: { lineStyle: { color: "rgba(112, 120, 115, 0.14)", type: "dashed" } },
        },
        {
          type: "value",
          name: "Temp °C",
          axisLabel: { color: "#B45309", formatter: "{value}°" },
          splitLine: { show: false },
        },
      ],
      series: [
        {
          name: "Rain Probability (%)",
          type: "bar",
          yAxisIndex: 0,
          barMaxWidth: 28,
          data: days.map((d: any) => d.rainfall_probability ?? null),
          itemStyle: {
            borderRadius: [6, 6, 0, 0],
            color: (params: any) => (params.value >= 50 ? "#0EA5E9" : "#7DD3FC"),
          },
        },
        {
          name: "Temperature (°C)",
          type: "line",
          yAxisIndex: 1,
          smooth: true,
          data: days.map((d: any) => d.temperature ?? null),
          lineStyle: { width: 2.5, color: "#B45309" },
          itemStyle: { color: "#B45309" },
        },
      ],
    }
  }, [forecast])

  const rainBreakdownOption = useMemo<echarts.EChartsCoreOption>(() => {
    const counts = history?.weather_counts
    const rainy = counts?.rainy ?? 0
    const humid = counts?.humid ?? 0
    const dry = counts?.dry ?? 0
    return {
      tooltip: { trigger: "item", formatter: "{b}: {c} slots ({d}%)" },
      legend: { bottom: 0, textStyle: { color: "#707873", fontSize: 11.5 } },
      series: [
        {
          type: "pie",
          radius: ["48%", "74%"],
          center: ["50%", "43%"],
          itemStyle: { borderRadius: 6, borderColor: "#FFFEFA", borderWidth: 2 },
          label: { show: false },
          data: [
            { name: "Rainy Windows", value: rainy, itemStyle: { color: "#0EA5E9" } },
            { name: "Humid / Mist", value: humid, itemStyle: { color: "#184E3B" } },
            { name: "Clear / Dry", value: dry, itemStyle: { color: "#E5A94C" } },
          ].filter((d) => d.value > 0),
        },
      ],
    }
  }, [history])



  return (
    <AppShell>
      <div className="space-y-6">
        <PageHeader
          title={t("weather.title")}
          subtitle={t("weather.subtitle")}
          actions={
            fields.length > 0 && (
              <div className="flex flex-wrap gap-2">
              <select aria-label={t("forecast.field")}
                className="v-input w-full sm:w-64 min-h-[44px] truncate"
                value={selectedId}
                onChange={(e) => setSelectedId(e.target.value)}
              >
                {fields.map((f) => (
                  <option key={f.id} value={f.id}>
                    {f.field_name} ({f.crop_type})
                  </option>
                ))}
              </select>
              <select aria-label={t("forecast.range")} className="v-input w-auto" value={hours}
                onChange={(event) => setHours(Number(event.target.value))}>
                <option value={24}>{t("home.day")}</option>
                <option value={120}>{t("home.fiveDays")}</option>
                <option value={336}>{t("home.fortnight")}</option>
              </select>
              <button type="button" className="v-btn-secondary" onClick={() => setRefresh((value) => value + 1)}>{t("nav.refresh")}</button>
              </div>
            )
          }
        />

        {error && <ErrorState message={error} onRetry={loadFields} />}

        {weatherError && <ErrorState message={weatherError} onRetry={() => setRefresh((value) => value + 1)} />}
        {!loading && !error && !fields.length && <p>{t("forecast.none")}</p>}
        {loading ? (
          <CardSkeleton lines={4} />
        ) : (
          <>
            <div className="grid grid-cols-2 lg:grid-cols-4 gap-3 sm:gap-4">
              <MetricCard
                label={t("forecast.temp")}
                value={current?.available ? `${current.temperature}°C` : "—"}
                sublabel={current?.recorded_at ? `${current.cached ? t("forecast.cached") : ""}${new Date(current.recorded_at).toLocaleString()}` : t("common.unavailable")}
                icon={<Thermometer size={15} />}
              />
              <MetricCard
                label={t("weather.humidity")}
                value={current?.available ? `${current.humidity}%` : "—"}
                sublabel="Relative air humidity"
                icon={<Droplets size={15} />}
              />
              <MetricCard
                label={t("forecast.recordedRain")}
                value={history?.rainfall_total_mm == null ? "—" : `${history.rainfall_total_mm} mm`}
                sublabel={`Past ${hours} hours`}
                icon={<CloudRain size={15} />}
                tone="info"
              />
              <MetricCard
                label={t("weather.wind")}
                value={current?.available ? `${current.wind_speed} m/s` : "—"}
                sublabel="Surface breeze"
                icon={<Wind size={15} />}
              />
            </div>

            {history && (history.readings.length > 0 || history.weather.length > 0) && (
              <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
                <div className="v-card p-5 lg:col-span-2 space-y-2">
                  <h2 className="text-[16px] font-semibold">{t("forecast.history")}</h2>
                  <p className="text-[12.5px] text-[var(--text-muted)]">{t("forecast.byHour")} </p>
                  <RainMoistureChart readings={history.readings} weather={history.weather} height={280} />
                </div>
                <div className="v-card p-5 space-y-2">
                  <h2 className="text-[16px] font-semibold">{t("forecast.mix")}</h2>
                  <p className="text-[12.5px] text-[var(--text-muted)]">{t("forecast.rainSamples")}</p>
                  <EChartBox option={rainBreakdownOption} height={260} description={t("forecast.mix")} />
                </div>
              </div>
            )}

            {history && !history.readings.length && !history.weather.length && <p>{t("forecast.noHistory")}</p>}
            {forecast && !forecast.available && <p>{t("forecast.noCurrent")}{forecast.freshness === "stale" ? " (last snapshot is stale)." : "."}</p>}
            {forecast?.forecast?.length > 0 && (
              <div className="v-card p-5 space-y-4">
                <div>
                  <h2 className="text-[16px] font-semibold">{t("weather.forecast")}</h2>
                  <p className="text-[12.5px] text-[var(--text-muted)]">{forecast.source} · {forecast.freshness} · {new Date(forecast.fetched_at).toLocaleString()}</p>
                </div>
                <EChartBox option={forecastChartOption} height={240} description={t("weather.forecast")} />
                <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-3 pt-2">
                  {forecast.forecast.map((d: any) => (
                    <div
                      key={d.date}
                      className={`p-3.5 rounded-xl border text-[13px] space-y-1.5 ${
                        (d.rainfall_probability || 0) >= 50
                          ? "bg-[#EDF5FA] dark:bg-[#0EA5E9]/10 border-[#0284C7]/30"
                          : "bg-[var(--bg-raised)] border-[var(--border-hairline)]"
                      }`}
                    >
                      <div className="flex items-center justify-between gap-2">
                        <span className="font-semibold mono text-[12px]">{d.date}</span>
                        {weatherIcon(d.conditions)}
                      </div>
                      <div className="text-[18px] font-semibold mono">{d.temperature == null ? "—" : `${d.temperature}°C`}</div>
                      <div className="text-[12px] text-[var(--text-secondary)]">
                        {d.conditions} ·{" "}
                        <span className="font-semibold text-[#0284C7]">
                          {d.rainfall_probability == null ? t("forecast.noChance") : `${d.rainfall_probability}% ${t("weather.rainChance")}`}
                        </span>
                      </div>
                    </div>
                  ))}
                </div>
              </div>
            )}
          </>
        )}
      </div>
    </AppShell>
  )
}
