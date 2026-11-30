"use client"

import Box from "@mui/material/Box"
import { useTranslation } from "react-i18next"
import { AlertCircle, CloudSun, Droplets, Info, MapPin, Wind } from "lucide-react"
import { formatDateTime } from "@/lib/utils"
import type { WeatherCurrent } from "@/lib/types"

export function WeatherCurrentCard({
  weather,
  fieldName,
  onRetry,
}: {
  weather: WeatherCurrent | null
  fieldName?: string
  onRetry?: () => void
}) {
  const { t, i18n } = useTranslation()
  const available = !!weather?.available

  if (!available) {
    const reason = weather?.reason
    return (
      <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"12px"}}}>
        <Box component="div" sx={{"display":"flex","alignItems":"center","gap":"8px","fontSize":14,"fontWeight":500}}>
          <AlertCircle style={{"height":"16px","width":"16px","color":"var(--mui-palette-warning-main)"}} aria-hidden="true" />
          {t("weather.unavailable")}
        </Box>
        <Box component="p" sx={{"fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>
          {reason === "no_location" ? t("weather.noLocation") : t("weather.providerUnavailable")}
        </Box>
        {reason === "no_location" && fieldName && (
          <Box component="p" sx={{"display":"flex","alignItems":"center","gap":"6px","fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
            <MapPin style={{}} aria-hidden="true" />
            {t("weather.addLocationFor", { field: fieldName })}
          </Box>
        )}
        {onRetry && (
          <Box component="button"
            type="button"
            onClick={onRetry}
            sx={{"borderRadius":"6px","borderColor":"var(--mui-palette-divider)","borderWidth":1,"px":"12px","py":"6px","fontSize":14}}
          >
            {t("common.retry")}
          </Box>
        )}
      </Box>
    )
  }

  return (
    <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"16px"}}}>
      <Box component="div" sx={{"display":"flex","alignItems":"baseline","justifyContent":"space-between","gap":"12px"}}>
        <Box component="div">
          <Box component="p" sx={{"fontSize":24,"fontWeight":700}}>
            {weather?.temperature == null ? "—" : `${Math.round(weather.temperature)}°C`}
          </Box>
          <Box component="p" sx={{"fontSize":14,"textTransform":"capitalize","color":"var(--mui-palette-text-secondary)"}}>
            {weather?.conditions || t("weather.conditionsNotStored")}
          </Box>
        </Box>
        <CloudSun style={{"height":"28px","width":"28px","color":"var(--mui-palette-text-secondary)"}} aria-hidden="true" />
      </Box>
      <Box component="dl" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"8px"},"fontSize":14}}>
        <Box component="div" sx={{"display":"flex","alignItems":"center","justifyContent":"space-between","gap":"12px"}}>
          <Box component="dt" sx={{"display":"flex","alignItems":"center","gap":"8px","color":"var(--mui-palette-text-secondary)"}}>
            <Droplets style={{}} aria-hidden="true" />
            {t("weather.humidity")}
          </Box>
          <Box component="dd">{weather?.humidity == null ? "—" : `${Math.round(weather.humidity)}%`}</Box>
        </Box>
        <Box component="div" sx={{"display":"flex","alignItems":"center","justifyContent":"space-between","gap":"12px"}}>
          <Box component="dt" sx={{"display":"flex","alignItems":"center","gap":"8px","color":"var(--mui-palette-text-secondary)"}}>
            <Droplets style={{}} aria-hidden="true" />
            {t("weather.rainfallProbability")}
          </Box>
          <Box component="dd">{weather?.rainfall_probability == null ? "—" : `${Math.round(weather.rainfall_probability)}%`}</Box>
        </Box>
        <Box component="div" sx={{"display":"flex","alignItems":"center","justifyContent":"space-between","gap":"12px"}}>
          <Box component="dt" sx={{"display":"flex","alignItems":"center","gap":"8px","color":"var(--mui-palette-text-secondary)"}}>
            <Wind style={{}} aria-hidden="true" />
            {t("weather.wind")}
          </Box>
          <Box component="dd">{weather?.wind_speed == null ? "—" : `${Math.round(weather.wind_speed)} km/h`}</Box>
        </Box>
      </Box>
      <Box component="div" sx={{"display":"flex","alignItems":"start","gap":"6px","borderWidth":1,"borderColor":"var(--mui-palette-divider)","pt":"8px","fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
        {weather?.cached ? (
          <>
            <AlertCircle style={{"marginTop":"2px","flexShrink":0,"color":"var(--mui-palette-warning-main)"}} aria-hidden="true" />
            <Box component="span">
              {t("weather.cached")} · {weather?.recorded_at ? formatDateTime(weather.recorded_at, i18n.language) : ""}
            </Box>
          </>
        ) : (
          <>
            <Info style={{"marginTop":"2px","flexShrink":0}} aria-hidden="true" />
            <Box component="span">{t("weather.sourceOpenweathermap")}</Box>
          </>
        )}
      </Box>
    </Box>
  )
}
