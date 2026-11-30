"use client"

import Box from "@mui/material/Box"
import { useMemo } from "react"
import { useTranslation } from "react-i18next"
import { Sparkles, ArrowRight, Droplets, CheckCircle2, AlertTriangle, ShieldAlert } from "lucide-react"
import type { FieldSummary, TodaySchedule, WeatherCurrent } from "@/lib/types"

interface NowBriefProps {
  selectedField?: FieldSummary | null
  weather?: WeatherCurrent | null
  schedule?: TodaySchedule | null
  onOpenAssistant?: () => void
}

export function NowBrief({ selectedField, weather, schedule, onOpenAssistant }: NowBriefProps) {
  const { t } = useTranslation()

  const briefText = useMemo(() => {
    if (!selectedField) {
      return "Select a field to receive real-time agronomic insights from the Verdant AI engine."
    }

    const fieldName = selectedField.field_name || "Field"
    const moisture = selectedField.latest_moisture != null ? `${selectedField.latest_moisture.toFixed(1)}%` : null
    const status = selectedField.status

    const todayEntry = schedule?.entries?.find(
      (e) => e.field_id === selectedField.id || e.field_name === fieldName
    )

    const weatherSnippet = weather?.temperature != null
      ? `${Math.round(weather.temperature)}°C ${weather.conditions ? `(${weather.conditions})` : ""}`
      : null

    let brief = `${fieldName}: `

    if (moisture) {
      if (status === "healthy") {
        brief += `Soil moisture is optimal at ${moisture}. `
      } else if (status === "needs_review") {
        brief += `Soil moisture at ${moisture} is near the stress threshold. `
      } else if (status === "critical") {
        brief += `Critical soil moisture depletion (${moisture}) requires immediate irrigation. `
      } else {
        brief += `Current soil moisture is ${moisture}. `
      }
    } else {
      brief += "No recent probe reading detected. "
    }

    if (weatherSnippet) {
      brief += `Weather is ${weatherSnippet}. `
    }

    if (todayEntry && todayEntry.estimated_volume_litres && todayEntry.estimated_volume_litres > 0) {
      const vol = Math.round(todayEntry.estimated_volume_litres).toLocaleString()
      const time = todayEntry.recommended_start_time || "06:00"
      brief += `Recommended irrigation of ${vol} L planned for ${time}.`
    } else if (todayEntry && (!todayEntry.estimated_volume_litres || todayEntry.estimated_volume_litres === 0)) {
      brief += "Soil water balance indicates no irrigation required today."
    } else {
      brief += "Monitoring active; re-check after the next scheduled telemetry sync."
    }

    return brief
  }, [selectedField, weather, schedule])

  const statusTone = useMemo(() => {
    if (!selectedField) return { color: "#386B55", bg: "rgba(56, 107, 85, 0.08)" }
    switch (selectedField.status) {
      case "critical":
        return { color: "#C65B4E", bg: "rgba(198, 91, 78, 0.12)", icon: ShieldAlert }
      case "needs_review":
        return { color: "#A66F24", bg: "rgba(166, 111, 36, 0.12)", icon: AlertTriangle }
      case "healthy":
      default:
        return { color: "#43866A", bg: "rgba(67, 134, 106, 0.12)", icon: CheckCircle2 }
    }
  }, [selectedField])

  const ToneIcon = statusTone.icon || Sparkles

  return (
    <Box
      component="section"
      aria-label="AI Agronomic Brief"
      sx={{
        position: "relative",
        p: { xs: 2, sm: 2.25 },
        borderRadius: "14px",
        backgroundColor: "rgba(255, 255, 255, 0.85)",
        backdropFilter: "blur(14px)",
        border: "1px solid rgba(56, 107, 85, 0.18)",
        boxShadow: "0 6px 18px -4px rgba(56, 107, 85, 0.08)",
        display: "flex",
        flexDirection: { xs: "column", sm: "row" },
        alignItems: { xs: "flex-start", sm: "center" },
        justifyContent: "space-between",
        gap: 1.5,
      }}
    >
      <Box component="div" sx={{ display: "flex", alignItems: "flex-start", gap: 1.5, minWidth: 0 }}>
        <Box
          component="div"
          sx={{
            flexShrink: 0,
            p: 1,
            borderRadius: "10px",
            backgroundColor: statusTone.bg,
            color: statusTone.color,
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
          }}
        >
          <Sparkles size={20} aria-hidden="true" />
        </Box>

        <Box component="div" sx={{ minWidth: 0 }}>
          <Box component="div" sx={{ display: "flex", alignItems: "center", gap: 1, flexWrap: "wrap" }}>
            <Box
              component="span"
              sx={{
                fontSize: 11,
                fontWeight: 750,
                textTransform: "uppercase",
                letterSpacing: "0.05em",
                color: "var(--mui-palette-primary-main)",
              }}
            >
              Now Brief · AI Model
            </Box>
            <Box
              component="span"
              sx={{
                fontSize: 10,
                px: 0.75,
                py: 0.2,
                borderRadius: "4px",
                bgcolor: statusTone.bg,
                color: statusTone.color,
                fontWeight: 700,
              }}
            >
              {selectedField?.status === "critical"
                ? "Attention Required"
                : selectedField?.status === "needs_review"
                ? "Caution"
                : "Active Tracking"}
            </Box>
          </Box>
          <Box
            component="p"
            sx={{
              mt: 0.5,
              fontSize: { xs: 13.5, sm: 14 },
              lineHeight: 1.5,
              color: "var(--mui-palette-text-primary)",
              fontWeight: 550,
            }}
          >
            {briefText}
          </Box>
        </Box>
      </Box>

      {onOpenAssistant && (
        <Box
          component="button"
          type="button"
          onClick={onOpenAssistant}
          sx={{
            flexShrink: 0,
            alignSelf: { xs: "flex-end", sm: "center" },
            display: "inline-flex",
            alignItems: "center",
            gap: 0.75,
            px: 1.5,
            py: 0.8,
            borderRadius: "8px",
            backgroundColor: "rgba(56, 107, 85, 0.08)",
            color: "var(--mui-palette-primary-main)",
            border: "1px solid rgba(56, 107, 85, 0.2)",
            fontSize: 12,
            fontWeight: 700,
            cursor: "pointer",
            transition: "all 180ms ease",
            "&:hover": {
              backgroundColor: "rgba(56, 107, 85, 0.16)",
              transform: "translateX(2px)",
            },
          }}
        >
          <span>Ask Agronomist AI</span>
          <ArrowRight size={14} aria-hidden="true" />
        </Box>
      )}
    </Box>
  )
}
