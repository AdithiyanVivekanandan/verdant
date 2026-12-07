"use client"

import React, { useMemo } from "react"
import type * as echarts from "echarts"
import { EChartBox } from "@/components/EChartBox"

export function StatusDonutChart({
  counts,
  height = 220,
}: {
  counts: { healthy: number; attention: number; critical: number; stale: number }
  height?: number
}) {
  const option = useMemo<echarts.EChartsCoreOption>(() => {
    const data = [
      { value: counts.healthy, name: "Healthy", itemStyle: { color: "#16794B" } },
      { value: counts.attention, name: "Needs Review", itemStyle: { color: "#B45309" } },
      { value: counts.critical, name: "Critical", itemStyle: { color: "#C82829" } },
      { value: counts.stale, name: "Stale", itemStyle: { color: "#647F9B" } },
    ].filter((d) => d.value > 0)

    return {
      tooltip: { trigger: "item", formatter: "{b}: {c} ({d}%)" },
      legend: {
        bottom: 0,
        itemWidth: 10,
        itemHeight: 10,
        textStyle: { color: "#707873", fontSize: 11.5 },
      },
      series: [
        {
          name: "Field Status",
          type: "pie",
          radius: ["50%", "76%"],
          center: ["50%", "44%"],
          avoidLabelOverlap: true,
          itemStyle: { borderRadius: 6, borderColor: "#FFFEFA", borderWidth: 2 },
          label: { show: false },
          data: data.length > 0 ? data : [{ value: 1, name: "No fields", itemStyle: { color: "#E6E7E2" } }],
        },
      ],
    }
  }, [counts])

  return <EChartBox option={option} height={height} />
}

export function CropAreaPieChart({
  fields,
  height = 220,
}: {
  fields: { crop_type: string; area_acres: number }[]
  height?: number
}) {
  const option = useMemo<echarts.EChartsCoreOption>(() => {
    const palette = ["#184E3B", "#43866A", "#0EA5E9", "#B45309", "#647F9B", "#76A44C"]
    const byCrop: Record<string, number> = {}
    for (const f of fields) {
      const c = f.crop_type || "Other"
      byCrop[c] = (byCrop[c] || 0) + Number(f.area_acres || 0)
    }
    const data = Object.entries(byCrop).map(([name, val], i) => ({
      name,
      value: Number(val.toFixed(2)),
      itemStyle: { color: palette[i % palette.length] },
    }))

    return {
      tooltip: { trigger: "item", formatter: "{b}: {c} acres ({d}%)" },
      legend: {
        bottom: 0,
        itemWidth: 10,
        itemHeight: 10,
        textStyle: { color: "#707873", fontSize: 11.5 },
      },
      series: [
        {
          name: "Crop Acres",
          type: "pie",
          radius: ["48%", "75%"],
          center: ["50%", "44%"],
          itemStyle: { borderRadius: 6, borderColor: "#FFFEFA", borderWidth: 2 },
          label: { show: false },
          data: data.length > 0 ? data : [{ value: 1, name: "No data", itemStyle: { color: "#E6E7E2" } }],
        },
      ],
    }
  }, [fields])

  return <EChartBox option={option} height={height} />
}
