"use client"

import Box from "@mui/material/Box"
import { useTranslation } from "react-i18next"
import {
  Area,
  AreaChart,
  CartesianGrid,
  ReferenceArea,
  ReferenceLine,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts"
import { formatDateTime } from "@/lib/utils"

export function ResponsiveLineChart({
  readings,
  field,
  thresholdLow,
  thresholdHigh,
}: {
  readings: any[]
  field: any
  thresholdLow?: number | null
  thresholdHigh?: number | null
}) {
  const { t, i18n } = useTranslation()

  // Agronomic reference bands (defaults calculated from crop/soil or thresholds)
  const fc = thresholdHigh ?? 65
  const madp = thresholdLow ?? 40
  const pwp = Math.max(10, Math.round(madp * 0.55))

  const sortedReadings = readings.slice().reverse()
  const data = sortedReadings.map((reading, idx) => {
    const val = reading.moisture_percentage == null ? null : Number(reading.moisture_percentage)
    let delta24h = null
    // Calculate 24h slope / delta if sufficient historical points exist
    if (idx > 0 && val !== null) {
      const prev = sortedReadings[Math.max(0, idx - 4)]?.moisture_percentage
      if (prev != null) {
        delta24h = val - Number(prev)
      }
    }
    return {
      time: reading.recorded_at ? formatDateTime(reading.recorded_at, i18n.language) : "",
      moisture: val,
      delta24h,
    }
  })

  const latestVal = data.length > 0 ? data[data.length - 1].moisture : null
  const currentStatus =
    latestVal == null
      ? null
      : latestVal >= madp
      ? { label: "Optimal Zone", color: "#43866A", bg: "rgba(67, 134, 106, 0.12)" }
      : latestVal >= pwp
      ? { label: "Depletion Stress", color: "#A66F24", bg: "rgba(166, 111, 36, 0.12)" }
      : { label: "Critical Danger", color: "#C65B4E", bg: "rgba(198, 91, 78, 0.12)" }

  // Custom modern agronomic tooltip
  const CustomTooltip = ({ active, payload, label }: any) => {
    if (active && payload && payload.length) {
      const point = payload[0].payload
      const m = point.moisture
      const zone =
        m == null
          ? null
          : m >= madp
          ? { label: "Optimal Zone", color: "#43866A" }
          : m >= pwp
          ? { label: "Depletion / Stress", color: "#A66F24" }
          : { label: "Wilting Danger", color: "#C65B4E" }

      return (
        <Box
          component="div"
          sx={{
            p: 1.5,
            borderRadius: "10px",
            backgroundColor: "rgba(255, 255, 255, 0.95)",
            backdropFilter: "blur(12px)",
            border: "1px solid rgba(56, 107, 85, 0.2)",
            boxShadow: "0 10px 25px -5px rgba(0,0,0,0.15)",
            minWidth: 180,
          }}
        >
          <Box component="div" sx={{ fontSize: 11, color: "var(--mui-palette-text-secondary)", mb: 0.5 }}>
            {label}
          </Box>
          <Box component="div" sx={{ display: "flex", alignItems: "baseline", gap: 1 }}>
            <Box component="span" sx={{ fontSize: 20, fontWeight: 800, color: "var(--mui-palette-text-primary)" }}>
              {m == null ? "—" : `${m.toFixed(1)}%`}
            </Box>
            <Box component="span" sx={{ fontSize: 12, color: "var(--mui-palette-text-secondary)" }}>
              {t("common.moisture")}
            </Box>
          </Box>
          {zone && (
            <Box
              component="div"
              sx={{
                mt: 0.75,
                display: "inline-flex",
                alignItems: "center",
                px: 1,
                py: 0.25,
                borderRadius: "6px",
                bgcolor: `${zone.color}18`,
                color: zone.color,
                fontSize: 11,
                fontWeight: 700,
              }}
            >
              ● {zone.label}
            </Box>
          )}
          {point.delta24h !== null && (
            <Box component="div" sx={{ mt: 0.5, fontSize: 11, color: "var(--mui-palette-text-secondary)" }}>
              24h Trend:{" "}
              <Box component="strong" sx={{ color: point.delta24h >= 0 ? "#43866A" : "#C65B4E" }}>
                {point.delta24h >= 0 ? "+" : ""}
                {point.delta24h.toFixed(1)}%
              </Box>
            </Box>
          )}
        </Box>
      )
    }
    return null
  }

  return (
    <Box component="figure" sx={{ "& > :not(style) ~ :not(style)": { mt: 1 } }}>
      <Box component="figcaption" sx={{ display: "flex", flexWrap: "wrap", alignItems: "center", justifyContent: "space-between", gap: 1 }}>
        <Box component="div" sx={{ fontSize: 14, color: "var(--mui-palette-text-secondary)" }}>
          {t("fieldDetail.chart.subtitle")}
        </Box>
        <Box component="div" sx={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: 1.5, fontSize: 11, fontWeight: 650 }}>
          <Box component="span" sx={{ display: "inline-flex", alignItems: "center", gap: 0.5, color: "#43866A" }}>
            <Box component="span" sx={{ width: 8, height: 8, borderRadius: "50%", bgcolor: "#43866A" }} />
            FC (Field Capacity): {fc}%
          </Box>
          <Box component="span" sx={{ display: "inline-flex", alignItems: "center", gap: 0.5, color: "#A66F24" }}>
            <Box component="span" sx={{ width: 8, height: 8, borderRadius: "50%", bgcolor: "#A66F24" }} />
            MADP (Stress Threshold): {madp}%
          </Box>
          <Box component="span" sx={{ display: "inline-flex", alignItems: "center", gap: 0.5, color: "#C65B4E" }}>
            <Box component="span" sx={{ width: 8, height: 8, borderRadius: "50%", bgcolor: "#C65B4E" }} />
            PWP (Wilting Point): {pwp}%
          </Box>
        </Box>
      </Box>

      <Box
        component="div"
        sx={{
          height: 280,
          width: "100%",
          position: "relative",
          borderRadius: "14px",
          p: 1,
          bgcolor: "rgba(255, 255, 255, 0.4)",
          border: "1px solid rgba(56, 107, 85, 0.12)",
        }}
        role="img"
        aria-label={t("fieldDetail.chart.ariaLabel", { field: field?.field_name || "" })}
      >
        <ResponsiveContainer width="100%" height="100%">
          <AreaChart data={data} margin={{ top: 12, right: 16, bottom: 0, left: -16 }}>
            <defs>
              <linearGradient id="moistureGradient" x1="0" y1="0" x2="0" y2="1">
                <stop offset="5%" stopColor="#43866A" stopOpacity={0.45} />
                <stop offset="60%" stopColor="#8BBDA3" stopOpacity={0.15} />
                <stop offset="95%" stopColor="#386B55" stopOpacity={0.0} />
              </linearGradient>
            </defs>

            <CartesianGrid strokeDasharray="3 3" vertical={false} stroke="rgba(112, 120, 115, 0.15)" />
            <XAxis dataKey="time" tick={{ fontSize: 11, fill: "var(--mui-palette-text-secondary)" }} minTickGap={28} />
            <YAxis domain={[0, 100]} tick={{ fontSize: 11, fill: "var(--mui-palette-text-secondary)" }} />
            <Tooltip content={<CustomTooltip />} />

            {/* Visual Agronomic Reference Bands */}
            <ReferenceArea y1={madp} y2={fc} fill="rgba(67, 134, 106, 0.08)" stroke="none" />
            <ReferenceArea y1={pwp} y2={madp} fill="rgba(166, 111, 36, 0.08)" stroke="none" />
            <ReferenceArea y1={0} y2={pwp} fill="rgba(198, 91, 78, 0.08)" stroke="none" />

            <ReferenceLine
              y={fc}
              stroke="#43866A"
              strokeDasharray="4 4"
              strokeWidth={1.5}
              label={{ value: "FC", position: "insideTopLeft", fontSize: 10, fill: "#43866A", fontWeight: 700 }}
            />
            <ReferenceLine
              y={madp}
              stroke="#A66F24"
              strokeDasharray="4 4"
              strokeWidth={1.5}
              label={{ value: "MADP", position: "insideTopLeft", fontSize: 10, fill: "#A66F24", fontWeight: 700 }}
            />
            <ReferenceLine
              y={pwp}
              stroke="#C65B4E"
              strokeDasharray="4 4"
              strokeWidth={1.5}
              label={{ value: "PWP", position: "insideBottomLeft", fontSize: 10, fill: "#C65B4E", fontWeight: 700 }}
            />

            <Area
              type="monotone"
              dataKey="moisture"
              stroke="#386B55"
              strokeWidth={2.5}
              fillOpacity={1}
              fill="url(#moistureGradient)"
              dot={{ r: 2.5, fill: "#386B55", strokeWidth: 1, stroke: "#ffffff" }}
              activeDot={{ r: 5, fill: "#43866A", stroke: "#ffffff", strokeWidth: 2 }}
              connectNulls={false}
              isAnimationActive={true}
              animationDuration={500}
            />
          </AreaChart>
        </ResponsiveContainer>
      </Box>

      {/* Screen reader table accessible backup */}
      <Box
        component="table"
        sx={{
          position: "absolute",
          width: 1,
          height: 1,
          padding: 0,
          margin: -1,
          overflow: "hidden",
          clip: "rect(0, 0, 0, 0)",
          whiteSpace: "nowrap",
          border: 0,
        }}
      >
        <Box component="caption">{t("fieldDetail.chart.tableCaption", { field: field?.field_name || "" })}</Box>
        <Box component="thead">
          <Box component="tr">
            <Box component="th" scope="col">{t("readings.history.timestamp")}</Box>
            <Box component="th" scope="col">{t("readings.history.moisture")}</Box>
          </Box>
        </Box>
        <Box component="tbody">
          {data.map((point, index) => (
            <Box component="tr" key={`${point.time}-${index}`}>
              <Box component="td">{point.time}</Box>
              <Box component="td">{point.moisture == null ? "—" : `${point.moisture}%`}</Box>
            </Box>
          ))}
        </Box>
      </Box>
    </Box>
  )
}
