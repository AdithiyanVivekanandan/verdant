"use client"

import Box from "@mui/material/Box"
import { useCallback, useEffect, useState } from "react"
import { useTranslation } from "react-i18next"
import {
  Activity,
  BarChart3,
  CalendarDays,
  Droplets,
  Info,
  Ruler,
  Timer,
} from "lucide-react"
import { api } from "@/lib/api"
import { Badge } from "@/components/ui/badge"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Skeleton } from "@/components/ui/skeleton"
import { Button } from "@/components/ui/button"
import {
  CropWaterUsageChart,
  FieldWaterUsageChart,
  PlannedVsActualChart,
  WaterConsumptionChart,
  WaterTrendChart,
  formatLitres,
} from "@/components/analytics/water-charts"
import { formatDate, formatNumber } from "@/lib/utils"
import type { WaterUsage, WaterUsageTrends } from "@/lib/types"

type Granularity = "day" | "week" | "month"

/**
 * Water usage reports.
 *
 * Every number comes from measured irrigation events. Where nothing has
 * been measured the page shows an explicit empty state instead of a chart
 * with invented data.
 */
export default function ReportsPage() {
  const { t, i18n } = useTranslation()
  const [usage, setUsage] = useState<WaterUsage | null>(null)
  const [trends, setTrends] = useState<WaterUsageTrends | null>(null)
  const [granularity, setGranularity] = useState<Granularity>("day")
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState("")

  const load = useCallback(async () => {
    setLoading(true)
    setError("")
    try {
      const [u, tr] = await Promise.all([
        api.get<WaterUsage>("/api/v1/analytics/water-usage"),
        api.get<WaterUsageTrends>("/api/v1/analytics/water-usage/trends?days=30"),
      ])
      setUsage(u)
      setTrends(tr)
    } catch (err: any) {
      setError(err.message || t("errors.networkError"))
    } finally {
      setLoading(false)
    }
  }, [t])

  useEffect(() => {
    load()
  }, [load])

  const series =
    granularity === "day"
      ? trends?.daily || []
      : granularity === "week"
        ? trends?.weekly || []
        : trends?.monthly || []

  const comparison = trends?.period_comparison

  return (
    <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"24px"}}}>
      <Box component="header">
        <Box component="h1" sx={{"fontSize":24,"fontWeight":700,"letterSpacing":"-.025em"}}>{t("analytics.reportsTitle")}</Box>
        <Box component="p" sx={{"mt":"4px","fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>{t("analytics.reportsSubtitle")}</Box>
      </Box>

      {error && (
        <Box component="div" role="alert" sx={{"borderRadius":"8px","borderColor":"var(--mui-palette-error-main)","borderWidth":1,"backgroundColor":"color-mix(in srgb, var(--mui-palette-error-main) 5%, transparent)","p":"16px","fontSize":14,"color":"var(--mui-palette-error-main)"}}>
          {error}
          <Box component="button" type="button" onClick={load} sx={{"ml":"8px","textDecoration":"underline"}}>
            {t("common.retry")}
          </Box>
        </Box>
      )}

      {loading ? (
        <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"16px"}}}>
          <Box component="div" sx={{"display":"grid","gap":"16px","sm":{"gridTemplateColumns":"repeat(2, minmax(0, 1fr))"},"lg":{"gridTemplateColumns":"repeat(4, minmax(0, 1fr))"}}}>
            {[1, 2, 3, 4].map((i) => <Skeleton key={i} sx={{"height":"96px","width":"100%"}} />)}
          </Box>
          <Skeleton sx={{"height":"288px","width":"100%"}} />
        </Box>
      ) : (
        <>
          {/* Core metrics ------------------------------------------------ */}
          <Box component="section" aria-labelledby="usage-metrics-heading" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"12px"}}}>
            <Box component="h2" id="usage-metrics-heading" sx={{"fontSize":18,"fontWeight":600}}>{t("analytics.coreMetrics")}</Box>
            <Box component="div" sx={{"display":"grid","gap":"16px","sm":{"gridTemplateColumns":"repeat(2, minmax(0, 1fr))"},"lg":{"gridTemplateColumns":"repeat(4, minmax(0, 1fr))"}}}>
              <Metric
                label={t("analytics.today")}
                value={formatLitres(trends?.period_totals.today.litres ?? 0)}
                sub={t("analytics.eventsCount", { count: trends?.period_totals.today.events ?? 0 })}
                icon={<Droplets style={{"height":"20px","width":"20px"}} aria-hidden="true" />}
                tone={{ bgcolor: "info.light", color: "info.dark" }}
              />
              <Metric
                label={t("analytics.thisWeek")}
                value={formatLitres(trends?.period_totals.this_week.litres ?? 0)}
                sub={t("analytics.eventsCount", { count: trends?.period_totals.this_week.events ?? 0 })}
                icon={<CalendarDays style={{"height":"20px","width":"20px"}} aria-hidden="true" />}
                tone={{ bgcolor: "secondary.light", color: "secondary.dark" }}
              />
              <Metric
                label={t("analytics.thisMonth")}
                value={formatLitres(trends?.period_totals.this_month.litres ?? 0)}
                sub={t("analytics.eventsCount", { count: trends?.period_totals.this_month.events ?? 0 })}
                icon={<BarChart3 style={{"height":"20px","width":"20px"}} aria-hidden="true" />}
                tone={{ bgcolor: "primary.light", color: "primary.dark" }}
              />
              <Metric
                label={t("analytics.averagePerEvent")}
                value={usage?.average_per_event_litres == null ? "—" : formatLitres(usage.average_per_event_litres)}
                sub={
                  usage?.irrigation_frequency_per_week == null
                    ? t("common.noData")
                    : t("analytics.perWeek", { count: usage.irrigation_frequency_per_week })
                }
                icon={<Timer style={{"height":"20px","width":"20px"}} aria-hidden="true" />}
                tone={{ bgcolor: "action.hover", color: "text.secondary" }}
              />
            </Box>

            <Card>
              <CardContent sx={{"display":"grid","gap":"12px","p":"16px","fontSize":14,"sm":{"gridTemplateColumns":"repeat(3, minmax(0, 1fr))"}}}>
                <Detail
                  label={t("analytics.litresPerAcre")}
                  value={usage?.litres_per_acre == null ? t("common.noData") : formatNumber(usage.litres_per_acre)}
                />
                <Detail
                  label={t("analytics.averageInterval")}
                  value={usage?.average_per_event_days == null ? t("common.noData") : t("analytics.daysValue", { count: usage.average_per_event_days })}
                />
                <Detail
                  label={t("analytics.unmeasuredEvents")}
                  value={formatNumber(usage?.unmeasured_event_count ?? 0)}
                />
              </CardContent>
            </Card>

            {(usage?.data_notes || []).length > 0 && (
              <Box component="ul" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"4px"}}}>
                {usage?.data_notes.map((note) => (
                  <Box component="li" key={note} sx={{"display":"flex","alignItems":"start","gap":"8px","fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
                    <Info style={{"marginTop":"2px","flexShrink":0}} aria-hidden="true" />
                    {note}
                  </Box>
                ))}
              </Box>
            )}
          </Box>

          {/* Consumption series ------------------------------------------ */}
          <Box component="section" aria-labelledby="consumption-heading" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"12px"}}}>
            <Box component="div" sx={{"display":"flex","flexWrap":"wrap","alignItems":"center","justifyContent":"space-between","gap":"12px"}}>
              <Box component="h2" id="consumption-heading" sx={{"fontSize":18,"fontWeight":600}}>{t("analytics.consumption")}</Box>
              <Box component="div" sx={{"display":"flex","gap":"4px"}} role="group" aria-label={t("analytics.granularity")}>
                {(["day", "week", "month"] as const).map((value) => (
                  <Button
                    key={value}
                    variant={granularity === value ? "secondary" : "ghost"}
                    size="sm"
                    aria-pressed={granularity === value}
                    onClick={() => setGranularity(value)}
                  >
                    {t(`analytics.${value}`)}
                  </Button>
                ))}
              </Box>
            </Box>
            <Card>
              <CardContent sx={{"pt":"16px"}}>
                <WaterConsumptionChart data={series} granularity={granularity} height={280} />
              </CardContent>
            </Card>
          </Box>

          {/* Comparison --------------------------------------------------- */}
          <Box component="section" aria-labelledby="comparison-heading" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"12px"}}}>
            <Box component="h2" id="comparison-heading" sx={{"fontSize":18,"fontWeight":600}}>{t("analytics.comparisons")}</Box>
            <Box component="div" sx={{"display":"grid","gap":"16px","lg":{"gridTemplateColumns":"repeat(2, minmax(0, 1fr))"}}}>
              <Card>
                <CardHeader>
                  <CardTitle sx={{"fontSize":16}}>{t("analytics.fieldWiseUsage")}</CardTitle>
                </CardHeader>
                <CardContent>
                  <FieldWaterUsageChart data={usage?.by_field || []} />
                </CardContent>
              </Card>
              <Card>
                <CardHeader>
                  <CardTitle sx={{"fontSize":16}}>{t("analytics.cropWiseUsage")}</CardTitle>
                </CardHeader>
                <CardContent>
                  <CropWaterUsageChart data={usage?.by_crop || []} />
                </CardContent>
              </Card>
              <Card>
                <CardHeader>
                  <CardTitle sx={{"fontSize":16}}>{t("analytics.plannedVsActual")}</CardTitle>
                </CardHeader>
                <CardContent>
                  <PlannedVsActualChart data={usage?.planned_vs_actual || []} />
                </CardContent>
              </Card>
              <Card>
                <CardHeader>
                  <CardTitle sx={{"fontSize":16}}>{t("analytics.weeklyTrend")}</CardTitle>
                </CardHeader>
                <CardContent>
                  <WaterTrendChart data={trends?.weekly || []} granularity="week" />
                </CardContent>
              </Card>
            </Box>

            {comparison && (
              <Card>
                <CardHeader>
                  <CardTitle sx={{"fontSize":16}}>{t("analytics.periodComparison")}</CardTitle>
                </CardHeader>
                <CardContent sx={{"display":"grid","gap":"12px","fontSize":14,"sm":{"gridTemplateColumns":"repeat(3, minmax(0, 1fr))"}}}>
                  <Detail
                    label={t("analytics.previousPeriod")}
                    value={formatLitres(comparison.previous_litres)}
                  />
                  <Detail
                    label={t("analytics.currentPeriod")}
                    value={formatLitres(comparison.current_litres)}
                  />
                  <Detail
                    label={t("analytics.change")}
                    value={
                      comparison.change_litres == null
                        ? t("analytics.noPreviousData")
                        : `${comparison.change_litres > 0 ? "+" : ""}${formatLitres(comparison.change_litres)}${
                            comparison.change_percent != null ? ` (${comparison.change_percent > 0 ? "+" : ""}${comparison.change_percent}%)` : ""
                          }`
                    }
                  />
                </CardContent>
              </Card>
            )}
          </Box>

          {/* Measured events --------------------------------------------- */}
          <Box component="section" aria-labelledby="events-heading" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"12px"}}}>
            <Box component="h2" id="events-heading" sx={{"fontSize":18,"fontWeight":600}}>{t("analytics.measuredEventsTitle")}</Box>
            <Card>
              <CardContent sx={{"pt":"16px"}}>
                {(usage?.by_day || []).length === 0 ? (
                  <Box component="p" sx={{"fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>{t("analytics.noMeasuredWater")}</Box>
                ) : (
                  <Box component="div" sx={{"overflowX":"auto"}}>
                    <Box component="table" sx={{"width":"100%","fontSize":14}}>
                      <Box component="thead">
                        <Box component="tr" sx={{"borderWidth":1,"borderColor":"var(--mui-palette-divider)"}}>
                          <Box component="th" scope="col" sx={{"pb":"8px","color":"var(--mui-palette-text-secondary)"}}>{t("analytics.date")}</Box>
                          <Box component="th" scope="col" sx={{"pb":"8px","color":"var(--mui-palette-text-secondary)"}}>{t("analytics.waterUsed")}</Box>
                          <Box component="th" scope="col" sx={{"pb":"8px","color":"var(--mui-palette-text-secondary)"}}>{t("analytics.eventsCount", { count: 0 }).replace("0", "#")}</Box>
                        </Box>
                      </Box>
                      <Box component="tbody">
                        {usage?.by_day.map((point) => (
                          <Box component="tr" key={point.date} sx={{"borderWidth":1,"borderColor":"color-mix(in srgb, var(--mui-palette-divider) 50%, transparent)"}}>
                            <Box component="td" sx={{"py":"8px"}}>{formatDate(point.date, i18n.language)}</Box>
                            <Box component="td" sx={{"py":"8px"}}>{formatLitres(point.total_litres)}</Box>
                            <Box component="td" sx={{"py":"8px"}}>{point.events}</Box>
                          </Box>
                        ))}
                      </Box>
                    </Box>
                  </Box>
                )}
              </CardContent>
            </Card>
          </Box>

          {/* Estimated against actual per schedule ------------------------ */}
          {(usage?.estimated_vs_actual || []).length > 0 && (
            <Box component="section" aria-labelledby="estimate-heading" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"12px"}}}>
              <Box component="h2" id="estimate-heading" sx={{"fontSize":18,"fontWeight":600}}>{t("analytics.estimateVsActualTitle")}</Box>
              <Card>
                <CardContent sx={{"pt":"16px"}}>
                  <Box component="div" sx={{"overflowX":"auto"}}>
                    <Box component="table" sx={{"width":"100%","fontSize":14}}>
                      <Box component="thead">
                        <Box component="tr" sx={{"borderWidth":1,"borderColor":"var(--mui-palette-divider)"}}>
                          <Box component="th" scope="col" sx={{"pb":"8px","color":"var(--mui-palette-text-secondary)"}}>{t("common.field")}</Box>
                          <Box component="th" scope="col" sx={{"pb":"8px","color":"var(--mui-palette-text-secondary)"}}>{t("analytics.date")}</Box>
                          <Box component="th" scope="col" sx={{"pb":"8px","color":"var(--mui-palette-text-secondary)"}}>{t("analytics.planned")}</Box>
                          <Box component="th" scope="col" sx={{"pb":"8px","color":"var(--mui-palette-text-secondary)"}}>{t("analytics.actual")}</Box>
                          <Box component="th" scope="col" sx={{"pb":"8px","color":"var(--mui-palette-text-secondary)"}}>{t("analytics.difference")}</Box>
                        </Box>
                      </Box>
                      <Box component="tbody">
                        {usage?.estimated_vs_actual.map((row) => (
                          <Box component="tr" key={row.schedule_id} sx={{"borderWidth":1,"borderColor":"color-mix(in srgb, var(--mui-palette-divider) 50%, transparent)"}}>
                            <Box component="td" sx={{"py":"8px"}}>{row.field_name || `#${row.field_id}`}</Box>
                            <Box component="td" sx={{"py":"8px"}}>{row.scheduled_date ? formatDate(row.scheduled_date, i18n.language) : "—"}</Box>
                            <Box component="td" sx={{"py":"8px"}}>{row.estimated_litres == null ? "—" : formatLitres(row.estimated_litres)}</Box>
                            <Box component="td" sx={{"py":"8px"}}>{row.actual_litres == null ? "—" : formatLitres(row.actual_litres)}</Box>
                            <Box component="td" sx={{"py":"8px"}}>
                              {row.difference_percent == null ? "—" : `${row.difference_percent > 0 ? "+" : ""}${row.difference_percent}%`}
                            </Box>
                          </Box>
                        ))}
                      </Box>
                    </Box>
                  </Box>
                </CardContent>
              </Card>
            </Box>
          )}

          <Box component="p" sx={{"display":"flex","alignItems":"start","gap":"8px","fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
            <Ruler style={{"marginTop":"2px","flexShrink":0}} aria-hidden="true" />
            {t("analytics.unitNote")}
          </Box>
        </>
      )}
    </Box>
  )
}

function Metric({
  label,
  value,
  sub,
  icon,
  tone,
}: {
  label: string
  value: React.ReactNode
  sub?: string
  icon: React.ReactNode
  tone: Record<string, string>
}) {
  return (
    <Card>
      <CardContent sx={{"display":"flex","alignItems":"center","gap":"12px","p":"16px"}}>
        <Box component="div" sx={{ borderRadius: 2, p: 1, ...tone }}>{icon}</Box>
        <Box component="div" sx={{"minWidth":"0px"}}>
          <Box component="p" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{label}</Box>
          <Box component="p" sx={{"overflow":"hidden","textOverflow":"ellipsis","whiteSpace":"nowrap","fontSize":20,"fontWeight":700}}>{value}</Box>
          {sub && <Box component="p" sx={{"overflow":"hidden","textOverflow":"ellipsis","whiteSpace":"nowrap","fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{sub}</Box>}
        </Box>
      </CardContent>
    </Card>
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
