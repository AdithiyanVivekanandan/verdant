"use client"

import { useEffect, useState } from "react"
import Box from "@mui/material/Box"
import { Droplets, Sparkles, Clock } from "lucide-react"
import { api } from "@/lib/api"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Badge } from "@/components/ui/badge"
import { Skeleton } from "@/components/ui/skeleton"

interface ScheduleDecisionResponse {
  field_id: number
  field_name: string
  ml_prediction: {
    model_name: string
    model_version: string
    horizons: {
      "1h_moisture_pct": number
      "6h_moisture_pct": number
      "12h_moisture_pct": number
      "24h_moisture_pct": number
    }
    uncertainty_pp: number
    irrigation_requirement: {
      necessary: boolean
      estimated_mm: number
      recommended_timing: string
    }
    crop_target_band: {
      low_pct: number
      high_pct: number
    }
  }
  schedule_decision: {
    action: string
    recommended_window: string
    recommended_irrigation_mm: number
    recommended_litres: number
    duration_minutes: number | null
    budget_capped: boolean
    constraints_applied: string[]
    summary: string
  }
}

export function IrrigationIntelligenceCard({ fieldId }: { fieldId: number }) {
  const [data, setData] = useState<ScheduleDecisionResponse | null>(null)
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    let active = true
    setLoading(true)
    api
      .post<ScheduleDecisionResponse>(`/api/v1/ml/schedule/${fieldId}`, {})
      .then((res) => {
        if (active) setData(res)
      })
      .catch(() => {
        if (active) setData(null)
      })
      .finally(() => {
        if (active) setLoading(false)
      })
    return () => {
      active = false
    }
  }, [fieldId])

  if (loading) {
    return <Skeleton className="h-[180px] w-full rounded-xl" />
  }
  if (!data) return null

  const { ml_prediction: ml, schedule_decision: dec } = data
  const badgeVariant =
    dec.action === "irrigate" ? "caution" : dec.action === "verify_soil_reading" ? "destructive" : "healthy"

  return (
    <Card>
      <CardHeader className="pb-2">
        <Box sx={{ display: "flex", alignItems: "center", justifyContent: "space-between", flexWrap: "wrap", gap: 1 }}>
          <CardTitle className="flex items-center gap-2 text-base font-semibold">
            <Sparkles size={18} className="text-[#386B55]" aria-hidden="true" />
            ML & FAO-56 Irrigation Intelligence
          </CardTitle>
          <Badge variant={badgeVariant}>{dec.action.replace(/_/g, " ")}</Badge>
        </Box>
      </CardHeader>
      <CardContent className="space-y-3">
        <Box sx={{ fontSize: "0.9375rem", fontWeight: 500 }}>{dec.summary}</Box>

        <Box sx={{ display: "grid", gridTemplateColumns: { xs: "repeat(2, 1fr)", sm: "repeat(4, 1fr)" }, gap: 1.5 }}>
          {(["1h", "6h", "12h", "24h"] as const).map((h) => (
            <Box key={h} sx={{ p: 1.25, borderRadius: 2, border: 1, borderColor: "divider", bgcolor: "background.default" }}>
              <Box sx={{ fontSize: "0.75rem", color: "text.secondary" }}>{h} forecast</Box>
              <Box sx={{ fontSize: "1.125rem", fontWeight: 700 }}>
                {ml.horizons[`${h}_moisture_pct` as keyof typeof ml.horizons]}%
              </Box>
            </Box>
          ))}
        </Box>

        <Box sx={{ display: "flex", flexWrap: "wrap", gap: 2, fontSize: "0.8125rem", color: "text.secondary" }}>
          <span className="inline-flex items-center gap-1">
            <Droplets size={14} aria-hidden="true" />
            Recommended: <strong>{dec.recommended_litres.toFixed(0)} L</strong> ({dec.recommended_irrigation_mm} mm)
          </span>
          <span className="inline-flex items-center gap-1">
            <Clock size={14} aria-hidden="true" />
            Window: <strong>{dec.recommended_window.replace(/_/g, " ")}</strong>
          </span>
          <span>
            Target: {ml.crop_target_band.low_pct}–{ml.crop_target_band.high_pct}% · Uncertainty: ±{ml.uncertainty_pp} pp
          </span>
        </Box>
      </CardContent>
    </Card>
  )
}
