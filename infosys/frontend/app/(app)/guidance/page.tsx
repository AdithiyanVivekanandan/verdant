"use client"

import Box from "@mui/material/Box"
import { useCallback, useEffect, useState } from "react"
import Link from "@/components/ui/link"
import { useTranslation } from "react-i18next"
import { CalendarClock, Info, Sprout } from "lucide-react"
import { api } from "@/lib/api"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Skeleton } from "@/components/ui/skeleton"
import { Badge } from "@/components/ui/badge"
import { IrrigationScheduleList } from "@/components/analytics/irrigation-schedule-list"
import { formatLitres } from "@/components/analytics/water-charts"
import type { Guidance, TodaySchedule } from "@/lib/types"

/**
 * Irrigation guidance and today's schedule.
 *
 * The schedule is generated on demand from the recorded data, then reused
 * for the day so the farmer never sees a duplicate entry.
 */
export default function GuidancePage() {
  const { t } = useTranslation()
  const [schedule, setSchedule] = useState<TodaySchedule | null>(null)
  const [guidance, setGuidance] = useState<Guidance[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState("")

  const load = useCallback(async () => {
    setLoading(true)
    setError("")
    try {
      const [s, g] = await Promise.all([
        api.get<TodaySchedule>("/api/v1/irrigation/schedule/today"),
        api.get<Guidance[]>("/api/v1/guidance/").catch(() => []),
      ])
      setSchedule(s)
      setGuidance(g)
    } catch (err: any) {
      setError(err.message || t("errors.networkError"))
    } finally {
      setLoading(false)
    }
  }, [t])

  useEffect(() => {
    load()
  }, [load])

  const entries = schedule?.entries || []
  const needsWater = entries.filter(
    (entry) => entry.priority === "critical" || entry.priority === "high" || entry.priority === "medium"
  )
  const canWait = entries.filter((entry) => entry.priority === "low")
  const uncertain = entries.filter((entry) => entry.priority === "uncertain")

  return (
    <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"24px"}}}>
      <Box component="header" sx={{"display":"flex","flexDirection":"column","justifyContent":"space-between","gap":"12px","sm":{"flexDirection":"row","alignItems":"end"}}}>
        <Box component="div">
          <Box component="h1" sx={{"fontSize":24,"fontWeight":700,"letterSpacing":"-.025em"}}>{t("schedule.title")}</Box>
          <Box component="p" sx={{"mt":"4px","fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>{t("guidance.subtitle")}</Box>
        </Box>
        {schedule && (
          <Box component="p" sx={{"fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>
            {schedule.date} · {schedule.timezone}
          </Box>
        )}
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
          <Skeleton sx={{"height":"96px","width":"100%"}} />
          <Skeleton sx={{"height":"256px","width":"100%"}} />
        </Box>
      ) : (
        <>
          <Card>
            <CardContent sx={{"& > :not(style) ~ :not(style)":{"marginTop":"12px"},"pt":"16px"}}>
              <Box component="p" sx={{"display":"flex","alignItems":"start","gap":"8px","borderRadius":"6px","borderColor":"color-mix(in srgb, var(--mui-palette-info-main) 30%, transparent)","borderWidth":1,"backgroundColor":"color-mix(in srgb, var(--mui-palette-info-main) 5%, transparent)","p":"12px","fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
                <Info style={{"marginTop":"2px","flexShrink":0,"color":"var(--mui-palette-info-main)"}} aria-hidden="true" />
                {schedule?.decision_support_notice || t("schedule.decisionSupportNotice")}
              </Box>
              <Box component="dl" sx={{"display":"grid","gridTemplateColumns":"repeat(3, minmax(0, 1fr))","gap":"12px","fontSize":14}}>
                <Box component="div">
                  <Box component="dt" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{t("schedule.needsIrrigation")}</Box>
                  <Box component="dd" sx={{"fontSize":18,"fontWeight":600}}>{needsWater.length}</Box>
                </Box>
                <Box component="div">
                  <Box component="dt" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{t("schedule.canWait")}</Box>
                  <Box component="dd" sx={{"fontSize":18,"fontWeight":600}}>{canWait.length}</Box>
                </Box>
                <Box component="div">
                  <Box component="dt" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{t("schedule.uncertain")}</Box>
                  <Box component="dd" sx={{"fontSize":18,"fontWeight":600}}>{uncertain.length}</Box>
                </Box>
              </Box>
              <Box component="p" sx={{"fontSize":14}}>
                <Box component="span" sx={{"color":"var(--mui-palette-text-secondary)"}}>{t("schedule.totalEstimatedToday")}: </Box>
                <Box component="span" sx={{"fontWeight":600}}>{formatLitres(schedule?.total_estimated_litres ?? 0)}</Box>
              </Box>
            </CardContent>
          </Card>

          <Box component="section" aria-labelledby="needs-water-heading" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"12px"}}}>
            <Box component="h2" id="needs-water-heading" sx={{"fontSize":18,"fontWeight":600}}>{t("schedule.needsIrrigation")}</Box>
            <IrrigationScheduleList
              entries={needsWater}
              onChanged={load}
              emptyTitle={t("schedule.emptyTitle")}
              emptyDescription={t("schedule.emptyDescription")}
              showDate
            />
          </Box>

          {uncertain.length > 0 && (
            <Box component="section" aria-labelledby="uncertain-heading" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"12px"}}}>
              <Box component="h2" id="uncertain-heading" sx={{"fontSize":18,"fontWeight":600}}>{t("schedule.uncertain")}</Box>
              <IrrigationScheduleList entries={uncertain} onChanged={load} showDate />
            </Box>
          )}

          {canWait.length > 0 && (
            <Box component="section" aria-labelledby="can-wait-heading" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"12px"}}}>
              <Box component="h2" id="can-wait-heading" sx={{"fontSize":18,"fontWeight":600}}>{t("schedule.canWait")}</Box>
              <IrrigationScheduleList entries={canWait} onChanged={load} showDate />
            </Box>
          )}

          <Box component="section" aria-labelledby="field-guidance-heading" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"12px"}}}>
            <Box component="h2" id="field-guidance-heading" sx={{"fontSize":18,"fontWeight":600}}>{t("guidance.title")}</Box>
            {guidance.length === 0 ? (
              <Box component="p" sx={{"fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>{t("common.noData")}</Box>
            ) : (
              <Box component="ul" sx={{"display":"grid","gap":"12px","sm":{"gridTemplateColumns":"repeat(2, minmax(0, 1fr))"}}}>
                {guidance.map((item) => (
                  <Box component="li" key={item.field_id} sx={{"borderRadius":"6px","borderColor":"var(--mui-palette-divider)","borderWidth":1,"p":"12px"}}>
                    <Box component="p" sx={{"display":"flex","flexWrap":"wrap","alignItems":"center","gap":"8px","fontWeight":500}}>
                      <Sprout style={{"height":"16px","width":"16px","color":"var(--mui-palette-primary-main)"}} aria-hidden="true" />
                      <Link href={`/fields/${item.field_id}`} sx={{"&:hover":{"textDecoration":"underline"}}}>
                        {item.field_name}
                      </Link>
                      <Badge variant={item.status === "critical" ? "destructive" : item.status === "healthy" ? "healthy" : "caution"}>
                        {t(`status.${item.status}`)}
                      </Badge>
                    </Box>
                    <Box component="p" sx={{"mt":"4px","fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>{item.headline}</Box>
                    <Box component="p" sx={{"mt":"4px","fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{item.explanation}</Box>
                    <Box component="p" sx={{"mt":"8px","display":"flex","alignItems":"center","gap":"6px","fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
                      <CalendarClock style={{}} aria-hidden="true" />
                      {t(`guidance.reason_${item.reason}`, { defaultValue: item.reason })}
                    </Box>
                  </Box>
                ))}
              </Box>
            )}
          </Box>

          <Button variant="outline" asChild sx={{"width":"100%"}}>
            <Link href="/fields">{t("dashboard.viewAllFields")}</Link>
          </Button>
        </>
      )}
    </Box>
  )
}
