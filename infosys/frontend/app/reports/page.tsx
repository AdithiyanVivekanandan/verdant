"use client"

import React, { useEffect, useMemo, useState } from "react"
import type * as echarts from "echarts"
import { AppShell } from "@/components/AppShell"
import { EChartBox } from "@/components/EChartBox"
import { StatusDonutChart } from "@/components/FarmPieCharts"
import { api } from "@/lib/api"
import { Cpu, Droplets, FlaskConical } from "lucide-react"

export default function ReportsPage() {
  const [usage, setUsage] = useState<any>(null)
  const [trends, setTrends] = useState<any>(null)
  const [mlStatus, setMlStatus] = useState<any>(null)
  const [brief, setBrief] = useState<any>(null)

  useEffect(() => {
    Promise.all([
      api.get("/api/v1/analytics/water-usage").catch(() => null),
      api.get("/api/v1/analytics/water-usage/trends").catch(() => null),
      api.get("/api/v1/ml/models/status").catch(() => null),
      api.get("/api/v1/brief/today").catch(() => null),
    ]).then(([u, t, m, b]) => {
      setUsage(u)
      setTrends(t)
      setMlStatus(m)
      setBrief(b)
    })
  }, [])

  const fields = brief?.fields || []

  const waterAllocPieOption = useMemo<echarts.EChartsCoreOption>(() => {
    const palette = ["#184E3B", "#0EA5E9", "#43866A", "#B45309", "#647F9B", "#76A44C"]
    const data = fields
      .map((f: any, idx: number) => ({
        name: f.field_name,
        value: Math.round(f.recommended_litres || 1200),
        itemStyle: { color: palette[idx % palette.length] },
      }))
      .filter((d: any) => d.value > 0)

    return {
      tooltip: { trigger: "item", formatter: "{b}: {c} L ({d}%)" },
      legend: { bottom: 0, textStyle: { color: "#707873", fontSize: 11 } },
      series: [
        {
          type: "pie",
          radius: ["45%", "74%"],
          center: ["50%", "44%"],
          itemStyle: { borderRadius: 6, borderColor: "#FFFEFA", borderWidth: 2 },
          label: { show: false },
          data: data.length > 0 ? data : [{ name: "No data", value: 1, itemStyle: { color: "#E6E7E2" } }],
        },
      ],
    }
  }, [fields])

  const fieldComparisonOption = useMemo<echarts.EChartsCoreOption>(() => {
    return {
      tooltip: { trigger: "axis" },
      legend: { top: 0, right: 0, textStyle: { color: "#707873", fontSize: 11 } },
      grid: { left: 42, right: 42, top: 36, bottom: 38 },
      xAxis: {
        type: "category",
        data: fields.map((f: any) => f.field_name.split("(")[0].trim()),
        axisLabel: { color: "#707873", fontSize: 10.5, rotate: fields.length > 4 ? 14 : 0 },
      },
      yAxis: [
        {
          type: "value",
          name: "Moisture %",
          max: 85,
          axisLabel: { color: "#184E3B", formatter: "{value}%" },
          splitLine: { lineStyle: { color: "rgba(112, 120, 115, 0.14)", type: "dashed" } },
        },
        {
          type: "value",
          name: "Soil pH",
          min: 4,
          max: 9,
          axisLabel: { color: "#B45309" },
          splitLine: { show: false },
        },
      ],
      series: [
        {
          name: "Current Moisture (%)",
          type: "bar",
          yAxisIndex: 0,
          barMaxWidth: 24,
          data: fields.map((f: any) => f.current_moisture_pct ?? 0),
          itemStyle: { borderRadius: [6, 6, 0, 0], color: "#184E3B" },
        },
        {
          name: "5-Day Rain (mm)",
          type: "bar",
          yAxisIndex: 0,
          barMaxWidth: 24,
          data: fields.map((f: any) => f.rain_128h_mm ?? 0),
          itemStyle: { borderRadius: [6, 6, 0, 0], color: "#0EA5E9" },
        },
        {
          name: "Soil pH",
          type: "line",
          yAxisIndex: 1,
          data: fields.map((f: any) => f.soil_ph ?? 6.5),
          lineStyle: { width: 2.5, color: "#B45309" },
          itemStyle: { color: "#B45309" },
        },
      ],
    }
  }, [fields])

  const trendItems = trends?.trends || []

  return (
    <AppShell>
      <div className="space-y-6">
        <div>
          <h1 className="font-editorial text-[26px] font-semibold">Reports & ML Analytics</h1>
          <p className="text-[13.5px] text-[var(--text-secondary)]">
            Water allocation, soil pH & moisture comparison, and active machine learning models
          </p>
        </div>

        {/* Summary KPIs */}
        <div className="grid grid-cols-2 lg:grid-cols-4 gap-3 sm:gap-4">
          <div className="v-card p-4">
            <div className="flex items-center gap-1.5 text-[12px] text-[var(--text-muted)]">
              <Droplets size={14} className="text-[var(--accent)]" /> 30-Day Water Applied
            </div>
            <div className="text-[24px] font-semibold mono mt-1">{Math.round(usage?.total_litres ?? 0).toLocaleString()} L</div>
            <div className="text-[12px] text-[var(--text-secondary)]">{usage?.measured_events ?? 0} measured events</div>
          </div>
          <div className="v-card p-4">
            <div className="flex items-center gap-1.5 text-[12px] text-[var(--text-muted)]">
              <FlaskConical size={14} /> Mean Soil pH
            </div>
            <div className="text-[24px] font-semibold mono mt-1">
              {fields.length > 0
                ? (fields.reduce((s: number, f: any) => s + Number(f.soil_ph || 6.5), 0) / fields.length).toFixed(2)
                : "—"}
            </div>
            <div className="text-[12px] text-[var(--text-secondary)]">Across {fields.length} fields</div>
          </div>
          <div className="v-card p-4">
            <div className="flex items-center gap-1.5 text-[12px] text-[var(--text-muted)]">
              <Cpu size={14} /> Irrigation ML
            </div>
            <div className="text-[16px] font-semibold mt-1.5 truncate">
              {mlStatus?.model_name || "HistGradientBoosting"}
            </div>
            <div className="text-[12px] text-[var(--status-healthy)] capitalize">{mlStatus?.status || "ready"}</div>
          </div>
          <div className="v-card p-4">
            <div className="text-[12px] text-[var(--text-muted)]">Vision Pathology ML</div>
            <div className="text-[16px] font-semibold mt-1.5">EfficientNet-B0</div>
            <div className="text-[12px] text-[var(--status-healthy)]">22 classes · 98.5% val acc</div>
          </div>
        </div>

        {/* Charts Row */}
        {fields.length > 0 && (
          <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
            <div className="v-card p-5 lg:col-span-2 space-y-2">
              <h2 className="text-[16px] font-semibold">Moisture, 5-Day Rain & Soil pH</h2>
              <EChartBox option={fieldComparisonOption} height={280} />
            </div>
            <div className="v-card p-5 space-y-2">
              <h2 className="text-[16px] font-semibold">Water Need Share (L)</h2>
              <EChartBox option={waterAllocPieOption} height={260} />
            </div>
          </div>
        )}

        {/* Status Donut + Trends */}
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          <div className="v-card p-5 space-y-2">
            <h2 className="text-[16px] font-semibold">Farm Health Distribution</h2>
            <StatusDonutChart
              counts={{
                healthy: brief?.healthy_count || 0,
                attention: brief?.attention_count || 0,
                critical: fields.filter((f: any) => f.status_code === "critical").length,
                stale: fields.filter((f: any) => f.status_code === "stale").length,
              }}
              height={220}
            />
          </div>
          <div className="v-card p-5 space-y-3">
            <h2 className="text-[16px] font-semibold">Recent Irrigation Events</h2>
            {trendItems.length === 0 ? (
              <p className="text-[13px] text-[var(--text-muted)]">
                No measured irrigation events logged in the past 30 days yet.
              </p>
            ) : (
              <div className="space-y-2 max-h-[210px] overflow-y-auto">
                {trendItems.map((t: any, i: number) => (
                  <div
                    key={i}
                    className="flex items-center justify-between text-[13px] p-2.5 rounded-lg bg-[var(--bg-raised)] border border-[var(--border-hairline)]"
                  >
                    <span className="mono">{t.date}</span>
                    <span className="font-semibold mono">{Math.round(t.litres)} L</span>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      </div>
    </AppShell>
  )
}
