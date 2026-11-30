"use client"

import Box from "@mui/material/Box"
import { useEffect, useState } from "react"
import Link from "@/components/ui/link"
import { useTranslation } from "react-i18next"
import { CloudSun, Droplets, MapPin, Wind } from "lucide-react"
import { api } from "@/lib/api"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Select, SelectOption } from "@/components/ui/select"
import { EmptyState } from "@/components/ui/empty-state"
import { WeatherCurrentCard } from "@/components/weather/weather-current"
import { formatDate } from "@/lib/utils"
import { fieldLocationLabel, getSelectedFieldId, setSelectedFieldId } from "@/lib/selected-field"
import type { Field, WeatherCurrent, WeatherForecast } from "@/lib/types"

export default function WeatherPage() {
  const { t, i18n } = useTranslation()
  const [fields, setFields] = useState<Field[]>([])
  const [selectedField, setSelectedField] = useState("")
  const [weather, setWeather] = useState<WeatherCurrent | null>(null)
  const [forecast, setForecast] = useState<WeatherForecast | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState("")

  useEffect(() => {
    api.get<Field[]>("/api/v1/fields/")
      .then((data) => {
        setFields(data)
        const queryField = Number(new URLSearchParams(window.location.search).get("field"))
        if (queryField && data.some((field) => field.id === queryField)) setSelectedField(String(queryField))
        else {
          const remembered = getSelectedFieldId()
          const initial = data.some((field) => String(field.id) === remembered) ? remembered : data.length ? String(data[0].id) : ""
          setSelectedField(initial)
          if (initial) setSelectedFieldId(initial)
        }
      })
      .catch((err: any) => setError(err.message || t("errors.networkError")))
  }, [])

  useEffect(() => {
    if (selectedField) loadWeather()
    if (selectedField) setSelectedFieldId(selectedField)
  }, [selectedField])

  async function loadWeather() {
    setLoading(true)
    setError("")
    setWeather(null)
    setForecast(null)
    try {
      const [current, days] = await Promise.all([
        api.get<WeatherCurrent>(`/api/v1/weather/current/${selectedField}`),
        api.get<WeatherForecast>(`/api/v1/weather/forecast/${selectedField}`).catch(() => null),
      ])
      setWeather(current)
      setForecast(days)
    } catch (err: any) {
      setError(err.message || t("errors.networkError"))
    } finally {
      setLoading(false)
    }
  }

  const field = fields.find((item) => String(item.id) === selectedField)
  const forecastDays = forecast?.available ? forecast.forecast : []

  return (
    <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"24px"}}}>
      <Box component="header">
        <Box component="h1" sx={{"fontSize":24,"fontWeight":700,"letterSpacing":"-.025em"}}>{t("weather.title")}</Box>
        <Box component="p" sx={{"mt":"4px","fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>{t("weather.subtitle")}</Box>
      </Box>

      {fields.length === 0 ? (
        <EmptyState
          icon={<CloudSun style={{"height":"32px","width":"32px"}} />}
          title={t("fields.noData")}
          description={t("fields.noFieldsDescription")}
          action={<Button asChild><Link href="/fields/new">{t("fields.registerField")}</Link></Button>}
        />
      ) : (
        <>
          <Card>
            <CardContent sx={{"display":"flex","flexDirection":"column","gap":"12px","p":"16px","sm":{"flexDirection":"row","alignItems":"end"}}}>
              <Box component="div" sx={{"width":"100%"}}>
                <Box component="label" htmlFor="weather-field" sx={{"mb":"6px","display":"block","fontSize":14,"fontWeight":500}}>{t("weather.selectField")}</Box>
                <Select id="weather-field" value={selectedField} onChange={(event) => setSelectedField(event.target.value)} sx={{"width":"100%"}}>
                  <SelectOption value="">{t("weather.selectField")}</SelectOption>
                  {fields.map((item) => <SelectOption key={item.id} value={item.id}>{item.field_name}</SelectOption>)}
                </Select>
              </Box>
              {field && (
                <Box component="p" sx={{"display":"flex","alignItems":"center","gap":"6px","fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
                  <MapPin style={{}} aria-hidden="true" />
                  {fieldLocationLabel(field)}
                </Box>
              )}
            </CardContent>
          </Card>

          {error && <Box component="div" role="alert" sx={{"borderRadius":"8px","borderColor":"var(--mui-palette-error-main)","borderWidth":1,"backgroundColor":"color-mix(in srgb, var(--mui-palette-error-main) 5%, transparent)","p":"16px","fontSize":14,"color":"var(--mui-palette-error-main)"}}>{error}</Box>}

          {loading && <Box component="p" sx={{"fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>{t("common.loading")}</Box>}

          {!loading && !selectedField && <EmptyState title={t("weather.selectField")} />}

          {!loading && selectedField && weather && (
            <Box component="div" sx={{"display":"grid","gap":"16px","lg":{"gridTemplateColumns":"repeat(2, minmax(0, 1fr))"}}}>
              <Card>
                <CardHeader><CardTitle sx={{"display":"flex","alignItems":"center","gap":"8px","fontSize":18}}><CloudSun style={{"height":"20px","width":"20px"}} aria-hidden="true" />{t("weather.current")}</CardTitle></CardHeader>
                <CardContent>
                  <WeatherCurrentCard weather={weather} fieldName={field?.field_name} onRetry={loadWeather} />
                </CardContent>
              </Card>

              <Card>
                <CardHeader><CardTitle sx={{"display":"flex","alignItems":"center","gap":"8px","fontSize":18}}><Droplets style={{"height":"20px","width":"20px"}} aria-hidden="true" />{t("weather.forecast")}</CardTitle></CardHeader>
                <CardContent>
                  {!forecast?.available ? (
                    <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"8px"},"fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>
                      <Box component="p">{t("weather.forecastUnavailable")}</Box>
                      {forecast?.reason === "no_location" && <Box component="p">{t("weather.noLocation")}</Box>}
                    </Box>
                  ) : forecastDays.length === 0 ? (
                    <Box component="p" sx={{"fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>{t("common.noData")}</Box>
                  ) : (
                    <Box component="ul" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"12px"}}}>
                      {forecastDays.map((day) => (
                        <Box component="li" key={day.date} sx={{"display":"grid","gridTemplateColumns":"repeat(2, minmax(0, 1fr))","gap":"8px","borderRadius":"6px","borderColor":"var(--mui-palette-divider)","borderWidth":1,"p":"12px","fontSize":14,"sm":{"gridTemplateColumns":"repeat(4, minmax(0, 1fr))"}}}>
                          <Box component="span" sx={{"fontWeight":500}}>{formatDate(day.date, i18n.language)}</Box>
                          <Box component="span" sx={{"textTransform":"capitalize","color":"var(--mui-palette-text-secondary)"}}>{day.conditions || t("common.unknown")}</Box>
                          <Box component="span" sx={{}}>{Math.round(day.temperature)}°C</Box>
                          <Box component="span" sx={{"display":"flex","alignItems":"center","gap":"4px","color":"var(--mui-palette-text-secondary)"}}><Droplets style={{}} aria-hidden="true" />{Math.round(day.rainfall_probability)}%</Box>
                          <Box component="span" sx={{"display":"flex","alignItems":"center","gap":"4px","fontSize":12,"color":"var(--mui-palette-text-secondary)"}}><Wind style={{}} aria-hidden="true" />{Math.round(day.wind_speed)} km/h</Box>
                          <Box component="span" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
                            {t("weather.humidity")}: {Math.round(day.humidity)}%
                          </Box>
                        </Box>
                      ))}
                    </Box>
                  )}
                </CardContent>
              </Card>
            </Box>
          )}

          <Box component="p" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
            {t("weather.footnote")}
          </Box>
        </>
      )}
    </Box>
  )
}
