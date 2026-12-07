"use client"

import React, { useEffect, useMemo, useState } from "react"
import type * as echarts from "echarts"
import { AppShell } from "@/components/AppShell"
import { EChartBox } from "@/components/EChartBox"
import { RainMoistureChart, HistoryReadingPoint, HistoryWeatherPoint } from "@/components/RainMoistureChart"
import { api } from "@/lib/api"
import { CloudRain, Droplets, Thermometer, Wind } from "lucide-react"

export default function WeatherPage() {
  const [fields, setFields] = useState<any[]>([])
  const [selectedId, setSelectedId] = useState("")
  const [current, setCurrent] = useState<any>(null)
  const [forecast, setForecast] = useState<any>(null)
  const [history, setHistory] = useState<{ readings: HistoryReadingPoint[]; weather: HistoryWeatherPoint[] } | null>(null)

  useEffect(() => {
    api
      .get<any[]>("/api/v1/fields/")
      .then((f) => {
        setFields(f)
        if (f[0]) setSelectedId(String(f[0].id))
      })
      .catch(() => {})
  }, [])

  useEffect(() => {
    if (!selectedId) return
    Promise.all([
      api.get(`/api/v1/weather/current/${selectedId}`).catch(() => null),
      api.get(`/api/v1/weather/forecast/${selectedId}`).catch(() => null),
      api.get(`/api/v1/weather/history/${selectedId}?hours=120`).catch(() => null),
    ]).then(([c, f, h]: any) => {
      setCurrent(c)
      setForecast(f)
      setHistory(h)
    })
  }, [selectedId])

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
          data: days.map((d: any) => d.rainfall_probability ?? 0),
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
          data: days.map((d: any) => d.temperature ?? 0),
          lineStyle: { width: 2.5, color: "#B45309" },
          itemStyle: { color: "#B45309" },
        },
      ],
    }
  }, [forecast])

  const rainBreakdownOption = useMemo<echarts.EChartsCoreOption>(() => {
    const pts = history?.weather || []
    const rainy = pts.filter((p) => (p.rainfall_mm || 0) > 0.2).length
    const humid = pts.filter((p) => (p.rainfall_mm || 0) <= 0.2 && p.humidity >= 75).length
    const dry = Math.max(0, pts.length - rainy - humid)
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
        <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
          <div>
            <h1 className="font-editorial text-[26px] font-semibold">Weather & Rainfall</h1>
            <p className="text-[13.5px] text-[var(--text-secondary)]">
              128-hour weather telemetry, bright rainfall range highlights, and 5-day forecast
            </p>
          </div>
          {fields.length > 0 && (
            <select
              className="v-input w-full sm:w-64"
              value={selectedId}
              onChange={(e) => setSelectedId(e.target.value)}
            >
              {fields.map((f) => (
                <option key={f.id} value={f.id}>
                  {f.field_name} ({f.crop_type})
                </option>
              ))}
            </select>
          )}
        </div>

        {/* Current Conditions */}
        <div className="grid grid-cols-2 lg:grid-cols-4 gap-3 sm:gap-4">
          <div className="v-card p-4">
            <div className="flex items-center gap-1.5 text-[12px] text-[var(--text-muted)]">
              <Thermometer size={14} /> Temperature
            </div>
            <div className="text-[24px] font-semibold mono mt-1">
              {current?.available ? `${current.temperature}°C` : "—"}
            </div>
            <div className="text-[12px] text-[var(--text-secondary)]">{current?.conditions || "Cached"}</div>
          </div>
          <div className="v-card p-4">
            <div className="flex items-center gap-1.5 text-[12px] text-[var(--text-muted)]">
              <Droplets size={14} /> Humidity
            </div>
            <div className="text-[24px] font-semibold mono mt-1">
              {current?.available ? `${current.humidity}%` : "—"}
            </div>
            <div className="text-[12px] text-[var(--text-secondary)]">Relative air humidity</div>
          </div>
          <div className="v-card p-4">
            <div className="flex items-center gap-1.5 text-[12px] text-[var(--text-muted)]">
              <CloudRain size={14} className="text-[#0284C7]" /> 5-Day Rainfall
            </div>
            <div className="text-[24px] font-semibold mono mt-1 text-[#0284C7]">
              {(history?.weather || []).reduce((s, w) => s + Number(w.rainfall_mm || 0), 0).toFixed(1)} mm
            </div>
            <div className="text-[12px] text-[var(--text-secondary)]">Past 120 hours</div>
          </div>
          <div className="v-card p-4">
            <div className="flex items-center gap-1.5 text-[12px] text-[var(--text-muted)]">
              <Wind size={14} /> Wind Speed
            </div>
            <div className="text-[24px] font-semibold mono mt-1">
              {current?.available ? `${current.wind_speed} m/s` : "—"}
            </div>
            <div className="text-[12px] text-[var(--text-secondary)]">Surface breeze</div>
          </div>
        </div>

        {/* 128h Moisture & Bright Rain Chart */}
        {history && (history.readings.length > 0 || history.weather.length > 0) && (
          <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
            <div className="v-card p-5 lg:col-span-2 space-y-2">
              <h2 className="text-[16px] font-semibold">5-Day Rainfall & Soil Moisture</h2>
              <p className="text-[12.5px] text-[var(--text-muted)]">
                Blue bars & bands highlight rain events
              </p>
              <RainMoistureChart readings={history.readings} weather={history.weather} height={280} />
            </div>
            <div className="v-card p-5 space-y-2">
              <h2 className="text-[16px] font-semibold">5-Day Weather Mix</h2>
              <p className="text-[12.5px] text-[var(--text-muted)]">Rainy vs clear intervals</p>
              <EChartBox option={rainBreakdownOption} height={260} />
            </div>
          </div>
        )}

        {/* 5-Day Forecast EChart + Cards */}
        {forecast?.forecast?.length > 0 && (
          <div className="v-card p-5 space-y-4">
            <div>
              <h2 className="text-[16px] font-semibold">5-Day Forecast & Rain Probability</h2>
              <p className="text-[12.5px] text-[var(--text-muted)]">
                Source: {forecast.source}
              </p>
            </div>
            <EChartBox option={forecastChartOption} height={240} />
            <div className="grid grid-cols-2 sm:grid-cols-5 gap-3 pt-2">
              {forecast.forecast.map((d: any) => (
                <div
                  key={d.date}
                  className={`p-3 rounded-xl border text-[13px] space-y-1 ${
                    (d.rainfall_probability || 0) >= 50
                      ? "bg-[#EDF5FA] border-[#0284C7]/30"
                      : "bg-[var(--bg-raised)] border-[var(--border-hairline)]"
                  }`}
                >
                  <div className="font-semibold mono text-[12px]">{d.date}</div>
                  <div className="text-[16px] font-semibold mono">{d.temperature}°C</div>
                  <div className="text-[12px] text-[var(--text-secondary)]">
                    {d.conditions} · <span className="font-semibold text-[#0284C7]">{d.rainfall_probability}% rain</span>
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
