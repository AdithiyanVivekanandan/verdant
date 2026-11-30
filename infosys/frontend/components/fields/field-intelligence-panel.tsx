"use client"

import Box from "@mui/material/Box"
import { useCallback, useEffect, useState } from "react"
import { useTranslation } from "react-i18next"
import {
  CalendarClock,
  Droplets,
  Info,
  Layers,
  TrendingDown,
  TrendingUp,
} from "lucide-react"
import { api } from "@/lib/api"
import { Badge } from "@/components/ui/badge"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Skeleton } from "@/components/ui/skeleton"
import { EmptyState } from "@/components/ui/empty-state"
import { IrrigationScheduleList } from "@/components/analytics/irrigation-schedule-list"
import { formatLitres } from "@/components/analytics/water-charts"
import { formatDateTime, formatNumber } from "@/lib/utils"
import type {
  FieldIrrigationSettings,
  IrrigationEvent,
  IrrigationSchedule,
  Prediction,
  PredictionHistory,
} from "@/lib/types"

/**
 * The intelligence view of a single field.
 *
 * It shows the irrigation requirement, the prediction history, today's
 * schedule, the recorded irrigation events, the water consumed by this
 * field and the application settings that make a volume estimate possible.
 */
export function FieldIntelligencePanel({
  fieldId,
  fieldName,
  onChanged,
}: {
  fieldId: number
  fieldName: string
  onChanged?: () => void
}) {
  const { t, i18n } = useTranslation()
  const [prediction, setPrediction] = useState<Prediction | null>(null)
  const [history, setHistory] = useState<PredictionHistory[]>([])
  const [events, setEvents] = useState<IrrigationEvent[]>([])
  const [schedule, setSchedule] = useState<IrrigationSchedule[]>([])
  const [settings, setSettings] = useState<FieldIrrigationSettings | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState("")

  const load = useCallback(async () => {
    setLoading(true)
    setError("")
    try {
      const [p, h, e, s, cfg] = await Promise.all([
        api.get<Prediction>(`/api/v1/irrigation/predictions/${fieldId}`).catch(() => null),
        api.get<PredictionHistory[]>(`/api/v1/irrigation/predictions/${fieldId}/history?limit=20`).catch(() => []),
        api.get<{ items: IrrigationEvent[] }>(`/api/v1/irrigation/events?field_id=${fieldId}&limit=50`).catch(() => ({ items: [] })),
        api.get<IrrigationSchedule[]>(`/api/v1/irrigation/schedule?field_id=${fieldId}&limit=10`).catch(() => []),
        api.get<FieldIrrigationSettings>(`/api/v1/irrigation/fields/${fieldId}/settings`).catch(() => null),
      ])
      setPrediction(p)
      setHistory(Array.isArray(h) ? h : [])
      setEvents(Array.isArray(e?.items) ? e.items : [])
      setSchedule(Array.isArray(s) ? s : [])
      setSettings(cfg)
    } catch (err: any) {
      setError(err.message || t("errors.networkError"))
    } finally {
      setLoading(false)
    }
  }, [fieldId, t])

  useEffect(() => {
    load()
  }, [load])

  const totalMeasured = events
    .filter((event) => event.water_volume_litres != null)
    .reduce((sum, event) => sum + (event.water_volume_litres || 0), 0)
  const unmeasuredCount = events.filter((event) => event.water_volume_litres == null).length

  const requirement = prediction?.requirement

  return (
    <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"16px"}}}>
      {error && (
        <Box component="div" role="alert" sx={{"borderRadius":"6px","borderColor":"color-mix(in srgb, var(--mui-palette-error-main) 40%, transparent)","borderWidth":1,"backgroundColor":"color-mix(in srgb, var(--mui-palette-error-main) 5%, transparent)","p":"12px","fontSize":14,"color":"var(--mui-palette-error-main)"}}>
          {error}
        </Box>
      )}

      <Card>
        <CardHeader sx={{"flexDirection":"row","alignItems":"center","justifyContent":"space-between","& > :not(style) ~ :not(style)":{"marginTop":"0px"}}}>
          <CardTitle sx={{"fontSize":18}}>{t("fieldDetail.intelligence.requirementTitle")}</CardTitle>
          {prediction && (
            <Badge variant={prediction.provisional ? "caution" : "healthy"}>
              {prediction.provisional
                ? t("model.status.provisional")
                : t("model.status.validated")}
            </Badge>
          )}
        </CardHeader>
        <CardContent sx={{"& > :not(style) ~ :not(style)":{"marginTop":"12px"}}}>
          {loading ? (
            <Skeleton sx={{"height":"160px","width":"100%"}} />
          ) : !prediction || prediction.model_status === "no_data" ? (
            <EmptyState
              icon={<Droplets style={{"height":"32px","width":"32px"}} />}
              title={t("fieldDetail.intelligence.noPrediction")}
              description={t("fieldDetail.intelligence.noPredictionDescription")}
            />
          ) : (
            <>
              <Box component="div" sx={{"display":"grid","gap":"12px","sm":{"gridTemplateColumns":"repeat(2, minmax(0, 1fr))"},"lg":{"gridTemplateColumns":"repeat(4, minmax(0, 1fr))"}}}>
                <Metric
                  label={t("fieldDetail.intelligence.currentMoisture")}
                  value={prediction.current_moisture == null ? "—" : `${prediction.current_moisture.toFixed(1)}%`}
                />
                <Metric
                  label={t("fieldDetail.intelligence.predictedMoisture")}
                  value={prediction.predicted_moisture == null ? "—" : `${prediction.predicted_moisture.toFixed(1)}%`}
                  icon={
                    (prediction.moisture_trend_pp_per_day ?? 0) >= 0 ? (
                      <TrendingUp style={{"height":"16px","width":"16px","color":"var(--mui-palette-success-main)"}} aria-hidden="true" />
                    ) : (
                      <TrendingDown style={{"height":"16px","width":"16px","color":"var(--mui-palette-warning-main)"}} aria-hidden="true" />
                    )
                  }
                />
                <Metric
                  label={t("fieldDetail.intelligence.requirementMm")}
                  value={prediction.irrigation_requirement_mm == null ? "—" : `${prediction.irrigation_requirement_mm.toFixed(1)} mm`}
                />
                <Metric
                  label={t("fieldDetail.intelligence.estimatedVolume")}
                  value={prediction.estimated_volume_litres == null ? "—" : formatLitres(prediction.estimated_volume_litres)}
                />
              </Box>

              <Box component="div" sx={{"borderRadius":"6px","borderColor":"var(--mui-palette-divider)","borderWidth":1,"backgroundColor":"color-mix(in srgb, var(--mui-palette-action-hover) 30%, transparent)","p":"12px","fontSize":14}}>
                <Box component="p" sx={{"fontWeight":600}}>{t("common.why")}</Box>
                <Box component="p" sx={{"mt":"4px","color":"var(--mui-palette-text-secondary)"}}>{prediction.reason}</Box>
              </Box>

              <Box component="dl" sx={{"display":"grid","gap":"12px","fontSize":14,"sm":{"gridTemplateColumns":"repeat(2, minmax(0, 1fr))"}}}>
                <Box component="div">
                  <Box component="dt" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{t("fieldDetail.intelligence.modelSource")}</Box>
                  <Box component="dd" sx={{"fontWeight":500}}>
                    {prediction.model_name}
                    {prediction.model_version ? ` · ${prediction.model_version}` : ""}
                  </Box>
                </Box>
                <Box component="div">
                  <Box component="dt" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{t("fieldDetail.intelligence.confidence")}</Box>
                  <Box component="dd" sx={{"fontWeight":500}}>
                    {Math.round(prediction.confidence * 100)}%
                  </Box>
                </Box>
                <Box component="div">
                  <Box component="dt" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{t("fieldDetail.intelligence.dataFreshness")}</Box>
                  <Box component="dd" sx={{"fontWeight":500}}>{t(`freshness.${prediction.data_freshness}`)}</Box>
                </Box>
                <Box component="div">
                  <Box component="dt" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{t("fieldDetail.intelligence.calculationVersion")}</Box>
                  <Box component="dd" sx={{"fontWeight":500}}>{prediction.calculation_version || "—"}</Box>
                </Box>
              </Box>

              {requirement && (
                <Box component="details" sx={{"borderRadius":"6px","borderColor":"var(--mui-palette-divider)","borderWidth":1,"p":"12px","fontSize":14}}>
                  <Box component="summary" sx={{"cursor":"pointer","fontWeight":500}}>
                    {t("fieldDetail.intelligence.howCalculated")}
                  </Box>
                  <Box component="dl" sx={{"mt":"8px","display":"grid","gap":"8px","sm":{"gridTemplateColumns":"repeat(2, minmax(0, 1fr))"}}}>
                    <Detail label={t("fieldDetail.intelligence.rootDepth")} value={requirement.root_depth_mm == null ? "—" : `${requirement.root_depth_mm.toFixed(0)} mm`} />
                    <Detail label={t("fieldDetail.intelligence.cropCoefficient")} value={requirement.kc == null ? "—" : requirement.kc.toFixed(2)} />
                    <Detail label={t("fieldDetail.intelligence.et0")} value={requirement.et0_mm == null ? t("common.noData") : `${requirement.et0_mm.toFixed(2)} mm`} />
                    <Detail label={t("fieldDetail.intelligence.cropWaterUse")} value={requirement.crop_water_use_mm == null ? t("common.noData") : `${requirement.crop_water_use_mm.toFixed(1)} mm`} />
                    <Detail label={t("fieldDetail.intelligence.depletion")} value={requirement.depletion_mm == null ? t("common.noData") : `${requirement.depletion_mm.toFixed(1)} mm`} />
                    <Detail label={t("fieldDetail.intelligence.effectiveRainfall")} value={requirement.effective_rainfall_mm == null ? t("common.noData") : `${requirement.effective_rainfall_mm.toFixed(1)} mm`} />
                    <Detail label={t("fieldDetail.intelligence.area")} value={requirement.area_ha == null ? "—" : `${requirement.area_ha.toFixed(2)} ha`} />
                    <Detail label={t("fieldDetail.intelligence.efficiency")} value={requirement.application_efficiency == null ? t("fieldDetail.intelligence.notSet") : `${Math.round(requirement.application_efficiency * 100)}%`} />
                  </Box>
                  {requirement.assumptions.length > 0 && (
                    <Box component="ul" sx={{"mt":"12px","& > :not(style) ~ :not(style)":{"marginTop":"4px"},"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
                      {requirement.assumptions.map((assumption) => (
                        <Box component="li" key={assumption} sx={{"display":"flex","gap":"8px"}}>
                          <Info style={{"marginTop":"2px","height":"12px","width":"12px","flexShrink":0}} aria-hidden="true" />
                          <Box component="span">{assumption}</Box>
                        </Box>
                      ))}
                    </Box>
                  )}
                  {requirement.missing_inputs.length > 0 && (
                    <Box component="p" sx={{"mt":"8px","fontSize":12,"color":"var(--mui-palette-warning-contrastText)"}}>
                      {t("fieldDetail.intelligence.missingInputs")}: {requirement.missing_inputs.join(", ")}
                    </Box>
                  )}
                </Box>
              )}

              {prediction.limitations.length > 0 && (
                <Box component="ul" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"4px"},"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
                  {prediction.limitations.map((limitation) => (
                    <Box component="li" key={limitation} sx={{"display":"flex","gap":"8px"}}>
                      <Info style={{"marginTop":"2px","height":"12px","width":"12px","flexShrink":0}} aria-hidden="true" />
                      <Box component="span">{limitation}</Box>
                    </Box>
                  ))}
                </Box>
              )}
            </>
          )}
        </CardContent>
      </Card>

      <Box component="div" sx={{"display":"grid","gap":"16px","lg":{"gridTemplateColumns":"repeat(2, minmax(0, 1fr))"}}}>
        <Card>
          <CardHeader sx={{"flexDirection":"row","alignItems":"center","justifyContent":"space-between","& > :not(style) ~ :not(style)":{"marginTop":"0px"}}}>
            <CardTitle sx={{"fontSize":18}}>{t("fieldDetail.intelligence.scheduleTitle")}</CardTitle>
            <CalendarClock style={{"height":"20px","width":"20px","color":"var(--mui-palette-text-secondary)"}} aria-hidden="true" />
          </CardHeader>
          <CardContent>
            {schedule.length === 0 ? (
              <Box component="p" sx={{"fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>{t("schedule.emptyDescription")}</Box>
            ) : (
              <IrrigationScheduleList
                entries={schedule}
                onChanged={() => {
                  load()
                  onChanged?.()
                }}
                showDate
              />
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader sx={{"flexDirection":"row","alignItems":"center","justifyContent":"space-between","& > :not(style) ~ :not(style)":{"marginTop":"0px"}}}>
            <CardTitle sx={{"fontSize":18}}>{t("fieldDetail.intelligence.waterTitle")}</CardTitle>
            <Layers style={{"height":"20px","width":"20px","color":"var(--mui-palette-text-secondary)"}} aria-hidden="true" />
          </CardHeader>
          <CardContent sx={{"& > :not(style) ~ :not(style)":{"marginTop":"12px"}}}>
            <Box component="dl" sx={{"display":"grid","gridTemplateColumns":"repeat(2, minmax(0, 1fr))","gap":"12px","fontSize":14}}>
              <Box component="div">
                <Box component="dt" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{t("analytics.totalWaterUsed")}</Box>
                <Box component="dd" sx={{"fontSize":18,"fontWeight":600}}>{formatLitres(totalMeasured)}</Box>
              </Box>
              <Box component="div">
                <Box component="dt" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{t("analytics.measuredEvents")}</Box>
                <Box component="dd" sx={{"fontSize":18,"fontWeight":600}}>{events.length - unmeasuredCount}</Box>
              </Box>
            </Box>
            {unmeasuredCount > 0 && (
              <Box component="p" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
                {t("analytics.unmeasuredEvents")}: {unmeasuredCount}. {t("analytics.unmeasuredNote")}
              </Box>
            )}

            {events.length === 0 ? (
              <Box component="p" sx={{"fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>{t("analytics.noIrrigationEvents")}</Box>
            ) : (
              <Box component="div" sx={{"maxHeight":"256px","overflowY":"auto"}}>
                <Box component="table" sx={{"width":"100%","fontSize":12}}>
                  <Box component="thead">
                    <Box component="tr" sx={{"borderWidth":1,"borderColor":"var(--mui-palette-divider)"}}>
                      <Box component="th" scope="col" sx={{"py":"4px"}}>{t("readings.history.timestamp")}</Box>
                      <Box component="th" scope="col" sx={{"py":"4px"}}>{t("fieldDetail.intelligence.waterApplied")}</Box>
                      <Box component="th" scope="col" sx={{"py":"4px"}}>{t("common.source")}</Box>
                    </Box>
                  </Box>
                  <Box component="tbody">
                    {events.map((event) => (
                      <Box component="tr" key={event.id} sx={{"borderWidth":1,"borderColor":"color-mix(in srgb, var(--mui-palette-divider) 40%, transparent)"}}>
                        <Box component="td" sx={{"py":"4px"}}>{formatDateTime(event.start_time, i18n.language)}</Box>
                        <Box component="td" sx={{"py":"4px"}}>
                          {event.water_volume_litres == null ? t("schedule.notRecorded") : formatLitres(event.water_volume_litres)}
                        </Box>
                        <Box component="td" sx={{"py":"4px"}}>{event.application_method || t("common.source")}</Box>
                      </Box>
                    ))}
                  </Box>
                </Box>
              </Box>
            )}
          </CardContent>
        </Card>
      </Box>

      <Card>
        <CardHeader>
          <CardTitle sx={{"fontSize":18}}>{t("fieldDetail.intelligence.predictionHistoryTitle")}</CardTitle>
        </CardHeader>
        <CardContent>
          {history.length === 0 ? (
            <Box component="p" sx={{"fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>{t("common.noData")}</Box>
          ) : (
            <Box component="div" sx={{"overflowX":"auto"}}>
              <Box component="table" sx={{"width":"100%","fontSize":14}}>
                <Box component="thead">
                  <Box component="tr" sx={{"borderWidth":1,"borderColor":"var(--mui-palette-divider)"}}>
                    <Box component="th" scope="col" sx={{"pb":"8px","color":"var(--mui-palette-text-secondary)"}}>{t("readings.history.timestamp")}</Box>
                    <Box component="th" scope="col" sx={{"pb":"8px","color":"var(--mui-palette-text-secondary)"}}>{t("fieldDetail.intelligence.predictedMoisture")}</Box>
                    <Box component="th" scope="col" sx={{"pb":"8px","color":"var(--mui-palette-text-secondary)"}}>{t("fieldDetail.intelligence.requirementMm")}</Box>
                    <Box component="th" scope="col" sx={{"pb":"8px","color":"var(--mui-palette-text-secondary)"}}>{t("fieldDetail.intelligence.estimatedVolume")}</Box>
                    <Box component="th" scope="col" sx={{"pb":"8px","color":"var(--mui-palette-text-secondary)"}}>{t("common.status")}</Box>
                  </Box>
                </Box>
                <Box component="tbody">
                  {history.map((row) => (
                    <Box component="tr" key={row.id} sx={{"borderWidth":1,"borderColor":"color-mix(in srgb, var(--mui-palette-divider) 50%, transparent)"}}>
                      <Box component="td" sx={{"py":"8px"}}>{formatDateTime(row.predicted_at, i18n.language)}</Box>
                      <Box component="td" sx={{"py":"8px"}}>{row.predicted_moisture == null ? "—" : `${row.predicted_moisture.toFixed(1)}%`}</Box>
                      <Box component="td" sx={{"py":"8px"}}>{row.irrigation_requirement_mm == null ? "—" : `${row.irrigation_requirement_mm.toFixed(1)} mm`}</Box>
                      <Box component="td" sx={{"py":"8px"}}>{row.estimated_volume_litres == null ? "—" : formatLitres(row.estimated_volume_litres)}</Box>
                      <Box component="td" sx={{"py":"8px"}}>
                        <Badge variant={row.status === "validated" ? "healthy" : "caution"}>
                          {t(`model.status.${row.status === "validated" ? "validated" : "provisional"}`)}
                        </Badge>
                      </Box>
                    </Box>
                  ))}
                </Box>
              </Box>
            </Box>
          )}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle sx={{"fontSize":18}}>{t("fieldDetail.intelligence.settingsTitle")}</CardTitle>
        </CardHeader>
        <CardContent sx={{"& > :not(style) ~ :not(style)":{"marginTop":"8px"},"fontSize":14}}>
          <Box component="p" sx={{"color":"var(--mui-palette-text-secondary)"}}>{t("fieldDetail.intelligence.settingsDescription")}</Box>
          <Box component="dl" sx={{"display":"grid","gap":"12px","sm":{"gridTemplateColumns":"repeat(2, minmax(0, 1fr))"}}}>
            <Detail label={t("fieldDetail.intelligence.applicationMethod")} value={settings?.application_method || t("fieldDetail.intelligence.notSet")} />
            <Detail label={t("fieldDetail.intelligence.applicationRate")} value={settings?.application_rate_litres_per_hour == null ? t("fieldDetail.intelligence.notSet") : `${formatNumber(settings.application_rate_litres_per_hour)} L/h`} />
            <Detail label={t("fieldDetail.intelligence.efficiency")} value={settings?.application_efficiency == null ? t("fieldDetail.intelligence.notSet") : `${Math.round(settings.application_efficiency * 100)}%`} />
            <Detail label={t("fieldDetail.intelligence.waterSource")} value={settings?.water_source || t("fieldDetail.intelligence.notSet")} />
          </Box>
        </CardContent>
      </Card>
    </Box>
  )
}

function Metric({ label, value, icon }: { label: string; value: React.ReactNode; icon?: React.ReactNode }) {
  return (
    <Box component="div" sx={{"borderRadius":"6px","borderColor":"var(--mui-palette-divider)","borderWidth":1,"p":"12px"}}>
      <Box component="p" sx={{"display":"flex","alignItems":"center","gap":"6px","fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
        {icon}
        {label}
      </Box>
      <Box component="p" sx={{"mt":"4px","fontSize":18,"fontWeight":600}}>{value}</Box>
    </Box>
  )
}

function Detail({ label, value }: { label: string; value: React.ReactNode }) {
  return (
    <Box component="div">
      <Box component="dt" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{label}</Box>
      <Box component="dd" sx={{"fontWeight":500}}>{value}</Box>
    </Box>
  )
}
