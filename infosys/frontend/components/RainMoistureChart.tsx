"use client"

import React, { useMemo } from "react"
import type * as echarts from "echarts"
import { useI18n } from "@/lib/i18n"
import { EChartBox } from "@/components/EChartBox"

export interface HistoryReadingPoint {
  recorded_at: string
  moisture_percentage: number
  soil_temperature?: number | null
}

export interface HistoryWeatherPoint {
  recorded_at: string
  temperature: number
  humidity: number
  rainfall_mm: number | null
  rainfall_probability: number | null
}

export function RainMoistureChart({
  readings,
  weather,
  thresholdLow,
  thresholdHigh,
  height = 300,
}: {
  readings: HistoryReadingPoint[]
  weather: HistoryWeatherPoint[]
  thresholdLow?: number
  thresholdHigh?: number
  height?: number
}) {
  const { lang, t } = useI18n()
  const option = useMemo<echarts.EChartsCoreOption>(() => {
    const labels: string[] = []
    const moistureSeries: (number | null)[] = []
    const rainSeries: (number | null)[] = []
    const tempSeries: (number | null)[] = []
    const hour = (timestamp: string) => Math.floor(new Date(timestamp).getTime() / 3_600_000)
    const weatherByHour = new Map(weather.map((point) => [hour(point.recorded_at), point]))
    const moistureByHour = new Map(readings.map((point) => [hour(point.recorded_at), point]))
    const hours = Array.from(new Set([...Array.from(weatherByHour.keys()), ...Array.from(moistureByHour.keys())])).sort((a, b) => a - b)
    for (const time of hours) {
      const date = new Date(time * 3_600_000)
      labels.push(date.toLocaleString(`${lang}-IN`, { month: "short", day: "numeric", hour: "2-digit" }))
      moistureSeries.push(moistureByHour.get(time)?.moisture_percentage ?? null)
      rainSeries.push(weatherByHour.get(time)?.rainfall_mm ?? null)
      tempSeries.push(weatherByHour.get(time)?.temperature ?? null)
    }

    return {
      tooltip: {
        trigger: "axis",
        backgroundColor: "rgba(23, 27, 23, 0.94)",
        borderColor: "rgba(255,255,255,0.12)",
        textStyle: { color: "#F7F5EE", fontSize: 12 },
        axisPointer: { type: "cross" },
      },
      legend: {
        top: 0,
        right: 0,
        itemWidth: 12,
        itemHeight: 8,
        textStyle: { color: "#707873", fontSize: 11.5 },
      },
      grid: {
        left: 40,
        right: 105,
        top: 38,
        bottom: 28,
        containLabel: false,
      },
      xAxis: {
        type: "category",
        data: labels,
        axisLine: { lineStyle: { color: "rgba(112, 120, 115, 0.25)" } },
        axisLabel: {
          color: "#707873",
          fontSize: 10.5,
          interval: Math.max(1, Math.floor(labels.length / 6)),
        },
      },
      yAxis: [
        {
          type: "value",
          name: t("reports.moistureAxis"),
          min: 0,
          max: 100,
          nameTextStyle: { color: "#707873", fontSize: 11 },
          splitLine: { lineStyle: { color: "rgba(112, 120, 115, 0.14)", type: "dashed" } },
          axisLabel: { color: "#707873", fontSize: 11, formatter: "{value}%" },
        },
        {
          type: "value",
          name: t("chart.rain"),
          min: 0,
          max: (val: { max: number }) => Math.max(12, Math.ceil(val.max * 1.35)),
          nameTextStyle: { color: "#0284C7", fontSize: 11, fontWeight: 600 },
          splitLine: { show: false },
          axisLabel: { color: "#0284C7", fontSize: 11, formatter: "{value}mm" },
        },
        { type: "value", name: t("chart.temperature"), offset: 58, splitLine: { show: false } },
      ],
      series: [
        {
          name: t("common.moisture"),
          type: "line",
          smooth: 0.35,
          yAxisIndex: 0,
          data: moistureSeries,
          symbol: "circle",
          symbolSize: 5,
          lineStyle: { width: 2.8, color: "#184E3B" },
          itemStyle: { color: "#184E3B" },
          areaStyle: {
            color: {
              type: "linear",
              x: 0,
              y: 0,
              x2: 0,
              y2: 1,
              colorStops: [
                { offset: 0, color: "rgba(24, 78, 59, 0.22)" },
                { offset: 1, color: "rgba(24, 78, 59, 0.02)" },
              ],
            },
          },
          markArea: thresholdLow != null && thresholdHigh != null ? {
            silent: true,
            data: [[
              { yAxis: thresholdLow, itemStyle: { color: "rgba(22, 121, 75, 0.09)" },
                label: { show: true, position: "insideTopLeft", formatter: `${t("chart.target")} ${thresholdLow}–${thresholdHigh}%` } },
              { yAxis: thresholdHigh },
            ]],
          } : undefined,
        },
        {
          name: t("chart.rain"),
          type: "bar",
          yAxisIndex: 1,
          data: rainSeries,
          barMaxWidth: 14,
          itemStyle: {
            borderRadius: [4, 4, 0, 0],
            color: "#0EA5E9",
          },
          emphasis: {
            itemStyle: { color: "#0284C7" },
          },
        },
        {
          name: t("chart.temperature"),
          type: "line",
          yAxisIndex: 2,
          data: tempSeries,
          smooth: true,
          symbol: "none",
          lineStyle: { width: 1.5, type: "dotted", color: "#B45309" },
          itemStyle: { color: "#B45309" },
        },
      ],
    }
  }, [readings, weather, thresholdLow, thresholdHigh, t, lang])

  return <EChartBox option={option} height={height} description={t("home.historyChart")} />
}
