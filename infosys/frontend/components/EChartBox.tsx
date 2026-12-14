"use client"

import React, { useEffect, useRef } from "react"
import * as echarts from "echarts"

export function EChartBox({
  option,
  height = 280,
  className = "",
  description,
}: {
  option: echarts.EChartsCoreOption
  height?: number
  className?: string
  description?: string
}) {
  const containerRef = useRef<HTMLDivElement>(null)
  const chartRef = useRef<echarts.ECharts | null>(null)

  useEffect(() => {
    const el = containerRef.current
    if (!el) return

    const chart = echarts.init(el)
    chartRef.current = chart
    const ro = new ResizeObserver(() => {
      chart.resize()
    })
    ro.observe(el)

    return () => {
      ro.disconnect()
      chart.dispose()
      chartRef.current = null
    }
  }, [])

  useEffect(() => {
    if (chartRef.current) {
      chartRef.current.setOption(option, true)
    }
  }, [option])

  return <div ref={containerRef} role={description ? "img" : undefined} aria-label={description} style={{ height }} className={`w-full ${className}`} />
}
