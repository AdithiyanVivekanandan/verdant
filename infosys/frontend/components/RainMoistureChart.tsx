"use client"

import React, { useMemo } from "react"
import type * as echarts from "echarts"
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
  rainfall_mm: number
  rainfall_probability: number
}

export function RainMoistureChart({
  readings,
  weather,
  thresholdLow = 28,
  thresholdHigh = 46,
  height = 300,
}: {
  readings: HistoryReadingPoint[]
  weather: HistoryWeatherPoint[]
  thresholdLow?: number
  thresholdHigh?: number
  height?: number
}) {
  const option = useMemo<echarts.EChartsCoreOption>(() => {
    const labels: string[] = []
    const moistureSeries: (number | null)[] = []
    const rainSeries: number[] = []
    const tempSeries: (number | null)[] = []

    const weatherByTs = new Map<string, HistoryWeatherPoint>()
    for (const w of weather) {
      weatherByTs.set(w.recorded_at.slice(0, 13), w)
    }

    const baseList = readings.length > 0 ? readings : weather.map((w) => ({ recorded_at: w.recorded_at, moisture_percentage: NaN }))

    // Detect contiguous rain ranges so we can highlight them brightly
    const rainRanges: [{ xAxis: number }, { xAxis: number }][] = []
    let rangeStart: number | null = null

    baseList.forEach((pt, idx) => {
      const d = new Date(pt.recorded_at)
      const label = `${d.toLocaleDateString([], { month: "short", day: "numeric" })} ${d.getHours().toString().padStart(2, "0")}:00`
      labels.push(label)
      moistureSeries.push(Number.isFinite(pt.moisture_percentage) ? pt.moisture_percentage : null)

      const w = weatherByTs.get(pt.recorded_at.slice(0, 13)) || weather[idx]
      const rain = w ? Number(w.rainfall_mm || 0) : 0
      rainSeries.push(rain)
      tempSeries.push(w ? Number(w.temperature) : null)

      if (rain > 0.2) {
        if (rangeStart === null) rangeStart = idx
      } else if (rangeStart !== null) {
        rainRanges.push([{ xAxis: rangeStart }, { xAxis: idx - 1 }])
        rangeStart = null
      }
    })
    if (rangeStart !== null) {
      rainRanges.push([{ xAxis: rangeStart }, { xAxis: baseList.length - 1 }])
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
        right: 42,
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
          name: "Moisture %",
          min: 0,
          max: 85,
          nameTextStyle: { color: "#707873", fontSize: 11 },
          splitLine: { lineStyle: { color: "rgba(112, 120, 115, 0.14)", type: "dashed" } },
          axisLabel: { color: "#707873", fontSize: 11, formatter: "{value}%" },
        },
        {
          type: "value",
          name: "Rain mm",
          min: 0,
          max: (val: { max: number }) => Math.max(12, Math.ceil(val.max * 1.35)),
          nameTextStyle: { color: "#0284C7", fontSize: 11, fontWeight: 600 },
          splitLine: { show: false },
          axisLabel: { color: "#0284C7", fontSize: 11, formatter: "{value}mm" },
        },
      ],
      series: [
        {
          name: "Soil Moisture (%)",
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
          markArea: {
            silent: true,
            items: [],
            data: [
              [
                {
                  yAxis: thresholdLow,
                  itemStyle: { color: "rgba(22, 121, 75, 0.09)" },
                  label: { show: true, position: "insideTopLeft", formatter: `Target ${thresholdLow}–${thresholdHigh}%`, color: "#16794B", fontSize: 10.5 },
                },
                { yAxis: thresholdHigh },
              ],
              ...rainRanges.map((r) => [
                {
                  ...r[0],
                  itemStyle: { color: "rgba(14, 165, 233, 0.14)" },
                  label: { show: true, position: "insideTop", formatter: "Rain Event", color: "#0284C7", fontSize: 10, fontWeight: 600 },
                },
                r[1],
              ]),
            ],
          },
        },
        {
          name: "Rainfall (mm)",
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
          name: "Air Temp (°C)",
          type: "line",
          yAxisIndex: 0,
          data: tempSeries,
          smooth: true,
          symbol: "none",
          lineStyle: { width: 1.5, type: "dotted", color: "#B45309" },
          itemStyle: { color: "#B45309" },
        },
      ],
    }
  }, [readings, weather, thresholdLow, thresholdHigh])

  return <EChartBox option={option} height={height} />
}
