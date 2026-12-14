"use client"

import React, { useMemo } from "react"
import type * as echarts from "echarts"
import { useI18n } from "@/lib/i18n"
import { EChartBox } from "@/components/EChartBox"

export function StatusDonutChart({
  counts,
  height = 220,
}: {
  counts: { healthy: number; attention: number; critical: number; stale: number; noData?: number }
  height?: number
}) {
  const { t } = useI18n()
  const option = useMemo<echarts.EChartsCoreOption>(() => {
    const data = [
      { value: counts.healthy, name: t("field.status.healthy"), itemStyle: { color: "#16794B" } },
      { value: counts.attention, name: t("field.status.needs_review"), itemStyle: { color: "#B45309" } },
      { value: counts.critical, name: t("field.status.critical"), itemStyle: { color: "#C82829" } },
      { value: counts.stale, name: t("field.status.stale"), itemStyle: { color: "#647F9B" } },
      { value: counts.noData ?? 0, name: t("field.status.no_data"), itemStyle: { color: "#A0A69F" } },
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
          name: t("home.fieldHealth"),
          type: "pie",
          radius: ["50%", "76%"],
          center: ["50%", "44%"],
          avoidLabelOverlap: true,
          itemStyle: { borderRadius: 6, borderColor: "#FFFEFA", borderWidth: 2 },
          label: { show: false },
          data,
        },
      ],
    }
  }, [counts, t])

  return <EChartBox option={option} height={height} description={t("home.fieldHealth")} />
}

export function CropAreaPieChart({
  fields,
  height = 220,
}: {
  fields: { crop_type: string; area_acres: number }[]
  height?: number
}) {
  const { t } = useI18n()
  const option = useMemo<echarts.EChartsCoreOption>(() => {
    const palette = ["#184E3B", "#43866A", "#0EA5E9", "#B45309", "#647F9B", "#76A44C"]
    const byCrop: Record<string, number> = {}
    for (const f of fields) {
      const c = f.crop_type ? t(`crop.${f.crop_type.toLowerCase()}`, f.crop_type) : t("common.unavailable")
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
          name: t("home.cropArea"),
          type: "pie",
          radius: ["48%", "75%"],
          center: ["50%", "44%"],
          itemStyle: { borderRadius: 6, borderColor: "#FFFEFA", borderWidth: 2 },
          label: { show: false },
          data,
        },
      ],
    }
  }, [fields, t])

  return <EChartBox option={option} height={height} description={t("home.cropArea")} />
}
