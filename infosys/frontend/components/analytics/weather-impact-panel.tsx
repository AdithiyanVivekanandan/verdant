"use client"

import Box from "@mui/material/Box"
import Skeleton from "@mui/material/Skeleton"
import { useMemo } from "react"
import { useTranslation } from "react-i18next"
import {
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts"
import { CloudRain, Thermometer, Wind } from "lucide-react"
import { formatDateTime } from "@/lib/utils"
import type { WeatherCurrent, WeatherForecast } from "@/lib/types"

const AXIS_STYLE = { fontSize: 11, fill: "var(--mui-palette-text-secondary)" }
const TOOLTIP_STYLE = {
  background: "var(--mui-palette-background-paper)",
  border: "1px solid var(--mui-palette-divider)",
  borderRadius: 6,
  fontSize: 12,
}

/**
 * Weather impact panel.
 *
 * Only metrics that the provider actually supplied are shown. When the
 * provider returned nothing, the panel says so instead of filling the
 * space with placeholders.
 */
export function WeatherImpactPanel({
  current,
  forecast,
  loading = false,
}: {
  current: WeatherCurrent | null
  forecast: WeatherForecast | null
  loading?: boolean
}) {
  const { t, i18n } = useTranslation()

  const forecastData = useMemo(
    () =>
      (forecast?.forecast || []).map((day) => ({
        ...day,
        label: new Date(day.date).toLocaleDateString(
          i18n.language === "en" ? "en-US" : i18n.language,
          { weekday: "short" }
        ),
      })),
    [forecast, i18n.language]
  )

  if (loading) {
    return <Box aria-label={t("common.loading")} role="status" sx={{ display: "grid", gridTemplateColumns: "repeat(2, minmax(0, 1fr))", gap: 1.5 }}>
      {[0, 1, 2, 3].map((item) => <Skeleton key={item} variant="rounded" height={76} sx={{ borderRadius: 1 }} />)}
    </Box>
  }

  if (!current || !current.available) {
    return (
      <Box component="div" sx={{"borderRadius":"6px","borderColor":"var(--mui-palette-divider)","borderWidth":1,"borderStyle":"dashed","p":"16px","fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>
        <Box component="p" sx={{"fontWeight":500,"color":"var(--mui-palette-text-primary)"}}>{t("weather.unavailable")}</Box>
        <Box component="p" sx={{"mt":"4px"}}>
          {current?.message || t("weather.unavailableShort")}
        </Box>
      </Box>
    )
  }

  const hasTemperature = typeof current.temperature === "number"
  const hasRainfallForecast = forecastData.some((day) => typeof day.rainfall_probability === "number")

  return (
    <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"16px"}}}>
      <Box component="dl" sx={{"display":"grid","gridTemplateColumns":"repeat(2, minmax(0, 1fr))","gap":"12px","sm":{"gridTemplateColumns":"repeat(4, minmax(0, 1fr))"}}}>
        <Box component="div" sx={{"borderRadius":"6px","borderColor":"var(--mui-palette-divider)","borderWidth":1,"p":"12px"}}>
          <Box component="dt" sx={{"display":"flex","alignItems":"center","gap":"6px","fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
            <Thermometer style={{}} aria-hidden="true" />
            {t("weather.temperature")}
          </Box>
          <Box component="dd" sx={{"mt":"4px","fontSize":18,"fontWeight":600}}>
            {hasTemperature ? `${current.temperature}°C` : "—"}
          </Box>
        </Box>
        <Box component="div" sx={{"borderRadius":"6px","borderColor":"var(--mui-palette-divider)","borderWidth":1,"p":"12px"}}>
          <Box component="dt" sx={{"display":"flex","alignItems":"center","gap":"6px","fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
            <CloudRain style={{}} aria-hidden="true" />
            {t("weather.rainProbability")}
          </Box>
          <Box component="dd" sx={{"mt":"4px","fontSize":18,"fontWeight":600}}>
            {current.rainfall_probability == null ? "—" : `${current.rainfall_probability}%`}
          </Box>
        </Box>
        <Box component="div" sx={{"borderRadius":"6px","borderColor":"var(--mui-palette-divider)","borderWidth":1,"p":"12px"}}>
          <Box component="dt" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{t("weather.humidity")}</Box>
          <Box component="dd" sx={{"mt":"4px","fontSize":18,"fontWeight":600}}>
            {current.humidity == null ? "—" : `${current.humidity}%`}
          </Box>
        </Box>
        <Box component="div" sx={{"borderRadius":"6px","borderColor":"var(--mui-palette-divider)","borderWidth":1,"p":"12px"}}>
          <Box component="dt" sx={{"display":"flex","alignItems":"center","gap":"6px","fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
            <Wind style={{}} aria-hidden="true" />
            {t("weather.wind")}
          </Box>
          <Box component="dd" sx={{"mt":"4px","fontSize":18,"fontWeight":600}}>
            {current.wind_speed == null ? "—" : `${current.wind_speed} m/s`}
          </Box>
        </Box>
      </Box>

      {forecastData.length > 0 && (
        <Box component="div" sx={{"display":"grid","gap":"16px","sm":{"gridTemplateColumns":"repeat(2, minmax(0, 1fr))"}}}>
          <Box component="div">
            <Box component="p" sx={{"mb":"4px","fontSize":14,"fontWeight":500}}>{t("weather.forecastTemperature")}</Box>
            <Box component="div" style={{ height: 170 }} role="img" aria-label={t("weather.forecastTemperature")}>
              <ResponsiveContainer width="100%" height="100%">
                <LineChart data={forecastData} margin={{ top: 8, right: 12, bottom: 0, left: -20 }}>
                  <CartesianGrid strokeDasharray="3 3" vertical={false} style={{"color":"color-mix(in srgb, var(--mui-palette-text-secondary) 20%, transparent)"}} />
                  <XAxis dataKey="label" tick={AXIS_STYLE} />
                  <YAxis tick={AXIS_STYLE} width={40} />
                  <Tooltip
                    formatter={(value: any, name: any) => [
                      `${value == null ? "—" : Number(value).toFixed(1)}°C`,
                      name === "temperature"
                        ? t("weather.temperature")
                        : name === "max_temperature"
                          ? t("weather.max")
                          : t("weather.min"),
                    ]}
                    contentStyle={TOOLTIP_STYLE}
                  />
                  <Line type="monotone" dataKey="max_temperature" stroke="var(--mui-palette-warning-main)" strokeWidth={2} dot={{ r: 2 }} isAnimationActive={true} animationDuration={400} />
                  <Line type="monotone" dataKey="min_temperature" stroke="var(--mui-palette-info-main)" strokeWidth={2} dot={{ r: 2 }} isAnimationActive={true} animationDuration={400} />
                </LineChart>
              </ResponsiveContainer>
            </Box>
          </Box>

          {hasRainfallForecast && (
            <Box component="div">
              <Box component="p" sx={{"mb":"4px","fontSize":14,"fontWeight":500}}>{t("weather.rainProbability")}</Box>
              <Box component="div" style={{ height: 170 }} role="img" aria-label={t("weather.rainProbability")}>
                <ResponsiveContainer width="100%" height="100%">
                  <BarChart data={forecastData} margin={{ top: 8, right: 12, bottom: 0, left: -20 }}>
                    <CartesianGrid strokeDasharray="3 3" vertical={false} style={{"color":"color-mix(in srgb, var(--mui-palette-text-secondary) 20%, transparent)"}} />
                    <XAxis dataKey="label" tick={AXIS_STYLE} />
                    <YAxis domain={[0, 100]} tick={AXIS_STYLE} width={40} />
                    <Tooltip
                      formatter={(value: any) => [`${value == null ? "—" : Number(value)}%`, t("weather.rainProbability")]}
                      contentStyle={TOOLTIP_STYLE}
                    />
                    <Bar dataKey="rainfall_probability" radius={[4, 4, 0, 0]} isAnimationActive={true} animationDuration={400}>
                      {forecastData.map((day, index) => (
                        <Cell
                          key={day.date}
                          fill={Number(day.rainfall_probability) >= 60 ? "var(--mui-palette-info-main)" : "var(--mui-palette-secondary-light)"}
                        />
                      ))}
                    </Bar>
                  </BarChart>
                </ResponsiveContainer>
              </Box>
            </Box>
          )}
        </Box>
      )}

      <Box component="p" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
        {t("weather.retrievedAt")}:{" "}
        {current.recorded_at ? formatDateTime(current.recorded_at, i18n.language) : "—"}
        {current.source ? ` · ${current.source}` : ""}
      </Box>
    </Box>
  )
}
