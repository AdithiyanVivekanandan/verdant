"use client"

import dynamic from "next/dynamic"
import Box from "@mui/material/Box"
import { useCallback, useEffect, useMemo, useState } from "react"
import Link from "@/components/ui/link"
import { useTranslation } from "react-i18next"
import {
  AlertCircle,
  ArrowRight,
  CheckCircle2,
  Clock,
  Droplets,
  CloudSun,
  Info,
  Map,
  Plus,
  Radio,
  Sprout,
  TrendingUp,
  MapPin,
} from "lucide-react"
import { api } from "@/lib/api"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Select, SelectOption } from "@/components/ui/select"
import { Skeleton } from "@/components/ui/skeleton"
import { EmptyState } from "@/components/ui/empty-state"
import { FieldCard } from "@/components/fields/field-card"
import { StatusBadge } from "@/components/fields/status-badge"
import {
  CropWaterUsageChart,
  FieldWaterUsageChart,
  PlannedVsActualChart,
  WaterConsumptionChart,
  WaterTrendChart,
  formatLitres,
} from "@/components/analytics/water-charts"
import { IrrigationScheduleList } from "@/components/analytics/irrigation-schedule-list"
import { MoistureTrendPanel } from "@/components/analytics/moisture-trend-panel"
import { WeatherImpactPanel } from "@/components/analytics/weather-impact-panel"
import { formatDate, formatDateTime } from "@/lib/utils"
import { ageLabel, freshnessLabel } from "@/lib/status"
import { fieldLocationLabel, getSelectedFieldId, setSelectedFieldId } from "@/lib/selected-field"
import { NowBrief } from "@/components/dashboard/now-brief"
import { FarmDailyBrief, type DailyBriefPayload } from "@/components/dashboard/farm-daily-brief"
import { useRealtimeUpdates } from "@/hooks/useRealtimeUpdates"
import { cacheUserPayload, getQueuedActions, readUserCachedPayload, syncPendingActions } from "@/lib/offline-queue"

const SarvamChatbot = dynamic(
  () => import("@/components/chatbot/sarvam-chatbot").then((m) => m.SarvamChatbot),
  { ssr: false }
)
import type {
  DashboardAnalytics,
  DashboardSummary,
  FieldSummary,
  Field,
  Profile,
  TodaySchedule,
  WeatherCurrent,
  WeatherForecast,
} from "@/lib/types"

export default function DashboardPage() {
  const { t, i18n } = useTranslation()
  const [profile, setProfile] = useState<Profile | null>(null)
  const [summary, setSummary] = useState<DashboardSummary | null>(null)
  const [fields, setFields] = useState<FieldSummary[]>([])
  const [locations, setLocations] = useState<Field[]>([])
  const [selectedFieldId, setSelectedFieldIdState] = useState("")
  const [analytics, setAnalytics] = useState<DashboardAnalytics | null>(null)
  const [schedule, setSchedule] = useState<TodaySchedule | null>(null)
  const [weather, setWeather] = useState<WeatherCurrent | null>(null)
  const [weatherLoading, setWeatherLoading] = useState(false)
  const [forecast, setForecast] = useState<WeatherForecast | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState("")
  const [chatOpen, setChatOpen] = useState(false)
  const [dailyBrief, setDailyBrief] = useState<DailyBriefPayload | null>(null)
  const [briefCached, setBriefCached] = useState(false)
  const [briefCachedAt, setBriefCachedAt] = useState<string | null>(null)
  const [pendingSyncCount, setPendingSyncCount] = useState(0)

  const loadData = useCallback(async () => {
    setLoading(true)
    setError("")
    const lang = (i18n.language || "en").slice(0, 2)
    try {
      const [p, briefRes, s, f, a, sc, fullFields] = await Promise.all([
        api.get<Profile>("/api/v1/auth/me").catch(() => null),
        api.get<DailyBriefPayload>(`/api/v1/brief/today?lang=${lang}`).catch(() => null),
        api.get<DashboardSummary>("/api/v1/dashboard/summary"),
        api.get<FieldSummary[]>("/api/v1/dashboard/fields"),
        api.get<DashboardAnalytics>("/api/v1/analytics/dashboard").catch(() => null),
        api.get<TodaySchedule>("/api/v1/irrigation/schedule/today").catch(() => null),
        api.get<Field[]>("/api/v1/fields/").catch(() => []),
      ])
      setProfile(p)
      if (briefRes) {
        setDailyBrief(briefRes)
        setBriefCached(false)
        setBriefCachedAt(null)
        if (p?.id) {
          cacheUserPayload(String(p.id), `daily_brief_${lang}`, briefRes).catch(() => {})
        }
      }
      if (p?.id) {
        await syncPendingActions(
          (ep, method, payload) =>
            method === "POST" ? api.post(ep, payload) : method === "PUT" ? api.put(ep, payload) : api.patch(ep, payload),
          String(p.id)
        ).catch(() => {})
        const queued = await getQueuedActions(String(p.id)).catch(() => [])
        setPendingSyncCount(queued.filter((q) => q.status !== "synced").length)
      }
      setSummary(s)
      setFields(f)
      setLocations(fullFields)
      const savedField = getSelectedFieldId()
      const preferredField = f.some((field) => String(field.id) === savedField) ? savedField : String(f[0]?.id || "")
      setSelectedFieldIdState(preferredField)
      if (preferredField) setSelectedFieldId(preferredField)
      setAnalytics(a)
      setSchedule(sc)
    } catch (err: any) {
      // Offline fallback: read user-scoped cached Daily Brief
      const cached = await readUserCachedPayload<DailyBriefPayload>(
        String(profile?.id || "anon"),
        `daily_brief_${lang}`
      ).catch(() => null)
      if (cached) {
        setDailyBrief(cached.data)
        setBriefCached(true)
        setBriefCachedAt(cached.cachedAt)
      } else {
        setError(err.message || t("errors.networkError"))
      }
    } finally {
      setLoading(false)
    }
  }, [t, i18n.language])

  useRealtimeUpdates((ev) => {
    if (ev.event_type === "field_reading_updated") {
      loadData()
    }
  })

  useEffect(() => {
    loadData()
  }, [loadData])

  useEffect(() => {
    if (!selectedFieldId) {
      setWeather(null)
      setForecast(null)
      setWeatherLoading(false)
      return
    }
    let active = true
    setWeatherLoading(true)
    setWeather(null)
    setForecast(null)
    Promise.all([
      api.get<WeatherCurrent>(`/api/v1/weather/current/${selectedFieldId}`),
      api.get<WeatherForecast>(`/api/v1/weather/forecast/${selectedFieldId}`).catch(() => null),
    ]).then(([current, days]) => {
      if (!active) return
      setWeather(current)
      setForecast(days)
    }).catch(() => {
      if (active) { setWeather(null); setForecast(null) }
    }).finally(() => {
      if (active) setWeatherLoading(false)
    })
    return () => { active = false }
  }, [selectedFieldId])

  const selectField = (fieldId: string) => {
    setSelectedFieldIdState(fieldId)
    setSelectedFieldId(fieldId)
  }
  const selectedLocation = locations.find((field) => String(field.id) === selectedFieldId)
  const locationLabel = selectedLocation ? fieldLocationLabel(selectedLocation) : ""

  const attentionFields = useMemo(
    () => fields.filter((field) => field.requires_attention),
    [fields]
  )

  const actionableSchedule = useMemo(
    () =>
      (schedule?.entries || []).filter(
        (entry) => entry.status === "pending" || entry.status === "accepted"
      ),
    [schedule]
  )

  if (loading) {
    return (
      <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"24px"}}}>
        <Skeleton sx={{"height":"36px","width":"224px"}} />
        <Box component="div" sx={{"display":"grid","gap":"16px","sm":{"gridTemplateColumns":"repeat(2, minmax(0, 1fr))"},"lg":{"gridTemplateColumns":"repeat(4, minmax(0, 1fr))"}}}>
          {[1, 2, 3, 4].map((i) => <Skeleton key={i} sx={{"height":"96px","width":"100%"}} />)}
        </Box>
        <Box component="div" sx={{"display":"grid","gap":"16px","lg":{"gridTemplateColumns":"repeat(3, minmax(0, 1fr))"}}}>
          <Skeleton sx={{"height":"288px","width":"100%"}} />
          <Skeleton sx={{"height":"288px","width":"100%"}} />
        </Box>
      </Box>
    )
  }

  return (
    <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"24px"}}}>
      {error && (
        <Box component="div" role="alert" sx={{"borderRadius":"8px","borderColor":"var(--mui-palette-error-main)","borderWidth":1,"backgroundColor":"color-mix(in srgb, var(--mui-palette-error-main) 5%, transparent)","p":"16px","fontSize":14,"color":"var(--mui-palette-error-main)"}}>
          {error}
          <Box component="button" type="button" onClick={loadData} sx={{"ml":"8px","textDecoration":"underline"}}>
            {t("common.retry")}
          </Box>
        </Box>
      )}

      {dailyBrief && (
        <FarmDailyBrief
          brief={dailyBrief}
          isCached={briefCached}
          cachedAt={briefCachedAt}
          pendingSyncCount={pendingSyncCount}
        />
      )}

      <Box component="header" sx={{"display":"flex","flexDirection":"column","justifyContent":"space-between","gap":"12px","sm":{"flexDirection":"row","alignItems":"end"}}}>
        <Box component="div">
          <Box component="h1" sx={{"fontSize":24,"fontWeight":700,"letterSpacing":"-.025em"}}>
            {t("dashboard.greeting", { name: profile?.full_name || t("nav.account") })}
          </Box>
          <Box component="div" sx={{ mt: 0.75, display: "flex", flexWrap: "wrap", alignItems: "center", gap: 1, color: "text.secondary", fontSize: 14 }}>
            <MapPin size={15} aria-hidden="true" />
            <Box component="span">{locationLabel || t("weather.noLocation")}</Box>
            <Box component="span" sx={{ color: "text.disabled" }}>·</Box>
            <Box component="span">{formatDate(new Date().toISOString(), i18n.language)}</Box>
          </Box>
          <Box component="div" sx={{ mt: 1.25, display: "flex", flexWrap: "wrap", alignItems: "center", gap: 1.5 }}>
            <Select
              value={selectedFieldId}
              onChange={(event) => selectField(event.target.value)}
              size="small"
              sx={{ minWidth: 180, maxWidth: 280, "& .MuiOutlinedInput-root": { borderRadius: 2.5, bgcolor: "background.paper" } }}
              aria-label={t("weather.selectField")}
            >
              {fields.map((field) => <SelectOption key={field.id} value={String(field.id)}>{field.field_name}</SelectOption>)}
            </Select>
            <Box component="div" sx={{ display: "flex", alignItems: "center", gap: 1, minHeight: 38, color: "text.secondary", fontSize: 13 }} aria-live="polite">
              <CloudSun size={17} aria-hidden="true" />
              {weather?.available ? (
                <>
                  <Box component="strong" sx={{ color: "text.primary", fontSize: 15 }}>{weather.temperature == null ? "—" : `${Math.round(weather.temperature)}°C`}</Box>
                  <Box component="span" sx={{ textTransform: "capitalize" }}>{weather.conditions || t("weather.current")}</Box>
                  {weather.humidity != null && <Box component="span">· {t("weather.humidity")} {Math.round(weather.humidity)}%</Box>}
                  {weather.rainfall_probability != null && <Box component="span">· {t("weather.rainfall")} {Math.round(weather.rainfall_probability)}%</Box>}
                  {weather.recorded_at && <Box component="span" sx={{ color: "text.disabled" }}>· {formatDateTime(weather.recorded_at, i18n.language)}</Box>}
                </>
              ) : <Box component="span">{weatherLoading ? t("common.loading") : weather ? t("weather.unavailable") : t("weather.unavailable")}</Box>}
            </Box>
          </Box>
        </Box>
        <Box component="div" sx={{"display":"flex","flexWrap":"wrap","gap":"8px"}}>
          <Button variant="outline" size="sm" asChild>
            <Link href="/readings"><Plus style={{"marginRight":"6px","height":"16px","width":"16px"}} aria-hidden="true" />{t("dashboard.addReading")}</Link>
          </Button>
          <Button size="sm" asChild>
            <Link href="/fields/new"><Map style={{"marginRight":"6px","height":"16px","width":"16px"}} aria-hidden="true" />{t("dashboard.addField")}</Link>
          </Button>
        </Box>
      </Box>

      {fields.length === 0 ? (
        <EmptyState
          icon={<Sprout style={{"height":"40px","width":"40px"}} />}
          title={t("dashboard.noFields")}
          description={t("dashboard.noFieldsSubtitle")}
          action={
            <Button asChild>
              <Link href="/fields/new">{t("dashboard.registerFirstField")}</Link>
            </Button>
          }
        />
      ) : (
        <>
          {/* AI Model Now Brief */}
          <NowBrief
            selectedField={fields.find((f) => String(f.id) === selectedFieldId) || fields[0]}
            weather={weather}
            schedule={schedule}
            onOpenAssistant={() => setChatOpen(true)}
          />

          {/* Farm overview: compact, glanceable tiles */}
          <Box component="section" aria-labelledby="overview-heading" sx={{ "& > :not(style) ~ :not(style)": { mt: 1.5 } }}>
            <Box component="h2" id="overview-heading" sx={{ fontSize: 18, fontWeight: 650 }}>{t("dashboard.overviewTitle")}</Box>
            <Box component="div" sx={{ display: "grid", gap: 1.25, gridTemplateColumns: "repeat(2, minmax(0, 1fr))", "@media (min-width:600px)": { gridTemplateColumns: "repeat(3, minmax(0, 1fr))" } }}>
              <Metric label={t("dashboard.totalFields")} value={analytics?.total_fields ?? summary?.total_fields ?? fields.length} icon={<Map size={21} aria-hidden="true" />} tone={{ bgcolor: "secondary.light", color: "secondary.dark" }} />
              <Metric label={t("dashboard.fieldsHealthy")} value={analytics?.fields_healthy ?? summary?.status_counts.healthy ?? "—"} icon={<CheckCircle2 size={21} aria-hidden="true" />} tone={{ bgcolor: "success.light", color: "success.dark" }} />
              <Metric label={t("dashboard.fieldsNeedingAttention")} value={analytics?.fields_requiring_attention ?? summary?.fields_requiring_attention ?? attentionFields.length} icon={<AlertCircle size={21} aria-hidden="true" />} tone={(analytics?.fields_requiring_attention ?? summary?.fields_requiring_attention ?? attentionFields.length) > 0 ? { bgcolor: "warning.light", color: "warning.dark" } : { bgcolor: "action.hover", color: "text.secondary" }} />
              <Metric label={t("dashboard.averageMoisture")} value={summary && summary.total_fields > summary.fields_with_no_data ? `${summary.average_moisture.toFixed(1)}%` : "—"} icon={<Droplets size={21} aria-hidden="true" />} tone={{ bgcolor: "warning.light", color: "warning.dark" }} />
              <Metric label={t("dashboard.waterUsedToday")} value={formatLitres(analytics?.water_usage_today_litres)} icon={<Droplets size={21} aria-hidden="true" />} tone={{ bgcolor: "info.light", color: "info.dark" }} />
              <Metric label={t("dashboard.sensorsReporting")} value={analytics?.sensors_reporting_recently ?? "—"} icon={<Radio size={21} aria-hidden="true" />} tone={{ bgcolor: "action.hover", color: "text.secondary" }} />
            </Box>
          </Box>

          {/* Attention list ----------------------------------------------- */}
          <Box component="section" aria-labelledby="attention-heading" sx={{ "& > :not(style) ~ :not(style)": { mt: 1.5 } }}>
            <Box sx={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 1 }}>
              <Box component="h2" id="attention-heading" sx={{ fontSize: 18, fontWeight: 650 }}>{t("dashboard.priorityTitle")}</Box>
              <Link href="/fields" sx={{ minHeight: 44, display: "inline-flex", alignItems: "center", px: 1, borderRadius: 1.5, fontSize: 14, fontWeight: 600, color: "primary.dark", "&:hover": { bgcolor: "action.hover" } }}>{t("dashboard.viewAllFields")}</Link>
            </Box>
            {attentionFields.length === 0 ? (
              <Card sx={{ bgcolor: "success.light", borderColor: "success.main" }}><CardContent sx={{ display: "flex", alignItems: "center", gap: 1.25 }}><CheckCircle2 color="var(--mui-palette-success-main)" /><Box component="p" sx={{ fontSize: 14, color: "text.primary" }}>{t("dashboard.priorityEmpty")}</Box></CardContent></Card>
            ) : (
              <Box component="ul" sx={{ display: "grid", gap: 1.5, gridTemplateColumns: "1fr", "@media (min-width:1000px)": { gridTemplateColumns: "repeat(2, minmax(0, 1fr))" } }}>
                {attentionFields.map((field) => {
                  const fieldLocation = locations.find((item) => item.id === field.id)
                  const reason = field.latest_moisture == null
                    ? t("guidance.reason_no_data")
                    : t(`guidance.reason_${field.status_reason}`, { moisture: field.latest_moisture.toFixed(1), low: field.threshold_low, high: field.threshold_high })
                  return <Box component="li" key={field.id}>
                    <Link href={`/fields/${field.id}`} sx={{ display: "block", height: "100%", color: "inherit", textDecoration: "none", borderRadius: 1, "&:focus-visible": { outline: "3px solid", outlineColor: "primary.main", outlineOffset: 2 } }}>
                      <Card sx={{ height: "100%", borderLeft: 4, borderLeftColor: field.status === "critical" ? "error.main" : field.status === "needs_review" ? "warning.main" : "info.main", transition: "transform 180ms ease, box-shadow 180ms ease", "&:hover": { transform: "translateY(-2px)", boxShadow: 3 }, "@media (prefers-reduced-motion: reduce)": { transition: "none", "&:hover": { transform: "none" } } }}>
                        <CardContent sx={{ p: 2, "&:last-child": { pb: 2 } }}>
                          <Box sx={{ display: "flex", alignItems: "flex-start", justifyContent: "space-between", gap: 1.5 }}>
                            <Box sx={{ minWidth: 0 }}>
                              <Box component="h3" sx={{ fontSize: 16, fontWeight: 650, overflowWrap: "anywhere" }}>{field.field_name}</Box>
                              <Box component="p" sx={{ mt: 0.5, display: "flex", alignItems: "center", gap: 0.75, color: "text.secondary", fontSize: 13 }}>
                                <MapPin size={15} aria-hidden="true" />{fieldLocation?.village || fieldLocation?.location || t("common.unknown")}
                              </Box>
                            </Box>
                            <StatusBadge status={field.status} />
                          </Box>
                          <Box sx={{ mt: 1.75, display: "flex", alignItems: "baseline", gap: 0.75 }}>
                            <Box component="strong" sx={{ fontSize: 25, lineHeight: 1.2, fontWeight: 700, color: field.latest_moisture == null ? "text.secondary" : "text.primary" }}>{field.latest_moisture == null ? "—" : `${field.latest_moisture.toFixed(1)}%`}</Box>
                            <Box component="span" sx={{ fontSize: 13, color: "text.secondary" }}>{t("common.moisture")}</Box>
                          </Box>
                          <Box component="p" sx={{ mt: 0.5, color: "text.secondary", fontSize: 13 }}>{reason}</Box>
                          <Box sx={{ mt: 1.5, display: "flex", flexWrap: "wrap", alignItems: "center", gap: 1 }}>
                            <Box component="span" sx={{ px: 1, py: 0.5, borderRadius: 1.5, bgcolor: field.has_sensor ? "info.light" : "action.hover", color: field.has_sensor ? "info.dark" : "text.secondary", fontSize: 12, fontWeight: 600 }}>{field.has_sensor ? `${t("common.sensor")}: ${freshnessLabel(t, field.freshness)}` : t("fields.card.noSensor")}</Box>
                            <Box component="span" sx={{ color: "text.secondary", fontSize: 12 }}>{t("common.lastUpdated")}: {field.last_updated ? formatDateTime(field.last_updated, i18n.language) : t("status.sensor_no_readings")}</Box>
                            <ArrowRight size={16} aria-hidden="true" style={{ marginLeft: "auto", color: "var(--mui-palette-text-secondary)" }} />
                          </Box>
                        </CardContent>
                      </Card>
                    </Link>
                  </Box>
                })}
              </Box>
            )}
          </Box>

          {/* 4. Irrigation schedule ------------------------------------- */}
          <Box component="section" aria-labelledby="schedule-heading" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"12px"}}}>
            <Box component="div" sx={{"display":"flex","alignItems":"center","justifyContent":"space-between"}}>
              <Box component="h2" id="schedule-heading" sx={{"fontSize":18,"fontWeight":600}}>{t("dashboard.scheduleTitle")}</Box>
              {schedule?.date && <Box component="span" sx={{"fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>{schedule.date}</Box>}
            </Box>
            <Card>
              <CardContent sx={{"& > :not(style) ~ :not(style)":{"marginTop":"12px"},"pt":"16px"}}>
                <Box component="p" sx={{"display":"flex","alignItems":"start","gap":"8px","borderRadius":"6px","borderColor":"color-mix(in srgb, var(--mui-palette-info-main) 30%, transparent)","borderWidth":1,"backgroundColor":"color-mix(in srgb, var(--mui-palette-info-main) 5%, transparent)","p":"12px","fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
                  <Info style={{"marginTop":"2px","flexShrink":0,"color":"var(--mui-palette-info-main)"}} aria-hidden="true" />
                  {schedule?.decision_support_notice || t("schedule.decisionSupportNotice")}
                </Box>
                <IrrigationScheduleList
                  entries={actionableSchedule}
                  fieldStatuses={fields}
                  onChanged={loadData}
                  emptyTitle={t("schedule.emptyTitle")}
                  emptyDescription={t("schedule.emptyDescription")}
                />
              </CardContent>
            </Card>
          </Box>

          {analytics && analytics.data_notes.length > 0 && <Box component="ul" sx={{ "& > :not(style) ~ :not(style)": { mt: 0.5 } }}>{analytics.data_notes.map((note) => <Box component="li" key={note} sx={{ display: "flex", alignItems: "start", gap: 1, fontSize: 12, color: "text.secondary" }}><Info size={15} aria-hidden="true" />{note}</Box>)}</Box>}

          <Box component="div" sx={{ display: "grid", gap: 1.5, gridTemplateColumns: "minmax(0, 1fr)", "@media (min-width:1000px)": { gridTemplateColumns: "minmax(0, 1.55fr) minmax(280px, 1fr)" }, alignItems: "start" }}>
            {/* 2. Soil moisture trends --------------------------------- */}
            <Box component="div" sx={{ minWidth: 0 }}>
              <MoistureTrendPanel fields={fields} selectedFieldId={selectedFieldId} onSelectedFieldChange={selectField} />
            </Box>

            {/* 5. Weather impact ---------------------------------------- */}
            <Card>
              <CardHeader sx={{"flexDirection":"row","alignItems":"center","justifyContent":"space-between","& > :not(style) ~ :not(style)":{"marginTop":"0px"}}}>
                <CardTitle sx={{"fontSize":18}}>{t("dashboard.weatherImpactTitle")}</CardTitle>
                <Link href="/weather" sx={{"fontSize":14,"color":"var(--mui-palette-primary-main)","&:hover":{"textDecoration":"underline"}}}>{t("common.details")}</Link>
              </CardHeader>
              <CardContent>
                <WeatherImpactPanel current={weather} forecast={forecast} loading={weatherLoading} />
              </CardContent>
            </Card>
          </Box>

          {/* Fields ------------------------------------------------------ */}
          <Box component="section" aria-labelledby="fields-heading" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"12px"}}}>
            <Box component="div" sx={{"display":"flex","alignItems":"center","justifyContent":"space-between"}}>
              <Box component="h2" id="fields-heading" sx={{"fontSize":18,"fontWeight":600}}>{t("dashboard.fieldsTitle")}</Box>
              <Link href="/fields" sx={{"fontSize":14,"color":"var(--mui-palette-primary-main)","&:hover":{"textDecoration":"underline"}}}>{t("dashboard.viewAllFields")}</Link>
            </Box>
            <Box component="div" sx={{"display":"grid","gap":"16px","sm":{"gridTemplateColumns":"repeat(2, minmax(0, 1fr))"},"xl":{"gridTemplateColumns":"repeat(3, minmax(0, 1fr))"}}}>
              {fields.map((field) => {
                const details = locations.find((item) => item.id === field.id)
                return <FieldCard key={field.id} field={field} location={details ? fieldLocationLabel(details) : undefined} growthStage={details?.growth_stage} />
              })}
            </Box>
          </Box>

          {/* 3. Water consumption analytics ----------------------------- */}
          <Box component="section" aria-labelledby="water-heading" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"12px"}}}>
            <Box component="div" sx={{"display":"flex","alignItems":"center","justifyContent":"space-between"}}>
              <Box component="h2" id="water-heading" sx={{"fontSize":18,"fontWeight":600}}>{t("dashboard.waterAnalyticsTitle")}</Box>
              <Link href="/reports" sx={{"fontSize":14,"color":"var(--mui-palette-primary-main)","&:hover":{"textDecoration":"underline"}}}>{t("dashboard.viewReports")}</Link>
            </Box>
          <Box component="div" sx={{ display: "grid", gap: 1.5, gridTemplateColumns: "minmax(0, 1fr)", "@media (min-width:1000px)": { gridTemplateColumns: "repeat(2, minmax(0, 1fr))" } }}>
              <Card>
                <CardHeader>
                  <CardTitle sx={{"fontSize":16}}>{t("analytics.dailyConsumption")}</CardTitle>
                </CardHeader>
                <CardContent>
                  <WaterConsumptionChart data={analytics?.daily_water_series || []} granularity="day" />
                </CardContent>
              </Card>
              <Card>
                <CardHeader>
                  <CardTitle sx={{"fontSize":16}}>{t("analytics.weeklyTrend")}</CardTitle>
                </CardHeader>
                <CardContent>
                  <WaterTrendChart data={analytics?.weekly_water_series || []} granularity="week" />
                </CardContent>
              </Card>
              <Card>
                <CardHeader>
                  <CardTitle sx={{"fontSize":16}}>{t("analytics.fieldWiseUsage")}</CardTitle>
                </CardHeader>
                <CardContent>
                  <FieldWaterUsageChart data={analytics?.field_water_usage || []} />
                </CardContent>
              </Card>
              <Card>
                <CardHeader>
                  <CardTitle sx={{"fontSize":16}}>{t("analytics.plannedVsActual")}</CardTitle>
                </CardHeader>
                <CardContent>
                  <PlannedVsActualChart data={analytics?.planned_vs_actual || []} />
                </CardContent>
              </Card>
            </Box>
          </Box>

          {/* 6. Crop and field insights ---------------------------------- */}
          <Box component="section" aria-labelledby="insights-heading" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"12px"}}}>
            <Box component="h2" id="insights-heading" sx={{"fontSize":18,"fontWeight":600}}>{t("dashboard.insightsTitle")}</Box>
            <Box component="div" sx={{"display":"grid","gap":"16px","lg":{"gridTemplateColumns":"repeat(3, minmax(0, 1fr))"}}}>
              <Card>
                <CardHeader>
                  <CardTitle sx={{"fontSize":16}}>{t("analytics.moistureStatusDistribution")}</CardTitle>
                </CardHeader>
                <CardContent>
                  {(analytics?.moisture_status_distribution || []).length === 0 ? (
                    <Box component="p" sx={{"fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>{t("common.noData")}</Box>
                  ) : (
                    <Box component="ul" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"8px"}}}>
                      {analytics?.moisture_status_distribution.map((item) => {
                        const total = analytics.moisture_status_distribution.reduce((sum, entry) => sum + entry.count, 0)
                        const percent = total > 0 ? Math.round((item.count / total) * 100) : 0
                        return (
                          <Box component="li" key={item.status}>
                            <Box component="div" sx={{"display":"flex","alignItems":"center","justifyContent":"space-between","fontSize":14}}>
                              <Box component="span" sx={{"display":"flex","alignItems":"center","gap":"8px"}}>
                                <StatusBadge status={item.status} />
                              </Box>
                              <Box component="span" sx={{"color":"var(--mui-palette-text-secondary)"}}>
                                {item.count} ({percent}%)
                              </Box>
                            </Box>
                          </Box>
                        )
                      })}
                    </Box>
                  )}
                </CardContent>
              </Card>

              <Card>
                <CardHeader>
                  <CardTitle sx={{"fontSize":16}}>{t("analytics.cropWiseUsage")}</CardTitle>
                </CardHeader>
                <CardContent>
                  <CropWaterUsageChart data={analytics?.crop_water_usage || []} />
                </CardContent>
              </Card>

              <Card>
                <CardHeader>
                  <CardTitle sx={{"fontSize":16}}>{t("analytics.fieldsNeedingMeasurements")}</CardTitle>
                </CardHeader>
                <CardContent>
                  {(analytics?.fields_needing_updated_measurements || []).length === 0 ? (
                    <Box component="p" sx={{"fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>{t("analytics.allFieldsUpdated")}</Box>
                  ) : (
                    <Box component="ul" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"8px"}}}>
                      {analytics?.fields_needing_updated_measurements.map((item) => (
                        <Box component="li" key={item.field_id} sx={{"display":"flex","alignItems":"center","justifyContent":"space-between","gap":"8px","fontSize":14}}>
                          <Link href={`/fields/${item.field_id}`} sx={{"fontWeight":500,"&:hover":{"textDecoration":"underline"}}}>
                            {item.field_name}
                          </Link>
                          <Box component="span" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
                            {item.age_hours == null ? t("freshness.missing") : ageLabel(t, item.age_hours)}
                          </Box>
                        </Box>
                      ))}
                    </Box>
                  )}
                </CardContent>
              </Card>
            </Box>
          </Box>

          {/* Recent activity ---------------------------------------------- */}
          <Card>
            <CardHeader sx={{"flexDirection":"row","alignItems":"center","justifyContent":"space-between","& > :not(style) ~ :not(style)":{"marginTop":"0px"}}}>
              <CardTitle sx={{"fontSize":18}}>{t("dashboard.recentActivity.title")}</CardTitle>
              <Link href="/readings" sx={{"fontSize":14,"color":"var(--mui-palette-primary-main)","&:hover":{"textDecoration":"underline"}}}>{t("common.details")}</Link>
            </CardHeader>
            <CardContent>
              {(analytics?.recent_irrigation_events || []).length === 0 ? (
                <Box component="p" sx={{"fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>{t("analytics.noIrrigationEvents")}</Box>
              ) : (
                <Box component="ul" sx={{"& > :not(style) ~ :not(style)":{"borderTop":"1px solid","borderColor":"divider"}}}>
                  {analytics?.recent_irrigation_events.map((event) => (
                    <Box component="li" key={event.id} sx={{"display":"flex","flexWrap":"wrap","alignItems":"center","justifyContent":"space-between","gap":"8px","py":"10px","fontSize":14}}>
                      <Box component="div" sx={{"display":"flex","alignItems":"center","gap":"8px"}}>
                        <Clock style={{"height":"16px","width":"16px","color":"var(--mui-palette-text-secondary)"}} aria-hidden="true" />
                        <Box component="span" sx={{"fontWeight":500}}>{event.field_name || `#${event.field_id}`}</Box>
                        <Box component="span" sx={{"color":"var(--mui-palette-text-secondary)"}}>
                          {event.water_volume_litres == null
                            ? t("schedule.notRecorded")
                            : formatLitres(event.water_volume_litres)}
                        </Box>
                      </Box>
                      <Box component="span" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
                        {formatDateTime(event.start_time, i18n.language)}
                      </Box>
                    </Box>
                  ))}
                </Box>
              )}
            </CardContent>
          </Card>

          <Box component="p" sx={{"display":"flex","alignItems":"center","gap":"8px","fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
            <TrendingUp style={{}} aria-hidden="true" />
            {t("analytics.dashboardFootnote")}
          </Box>
        </>
      )}

      {/* Multilingual Agronomist Chatbot with Action Execution */}
      <SarvamChatbot
        fields={fields}
        weather={weather}
        schedule={schedule}
        open={chatOpen}
        onToggle={() => setChatOpen((p) => !p)}
        onScheduleUpdated={loadData}
      />
    </Box>
  )
}

function Metric({ label, value, icon, tone }: { label: string; value: React.ReactNode; icon: React.ReactNode; tone: Record<string, string> }) {
  return (
    <Card sx={{ minHeight: { xs: 98, sm: 108 }, borderRadius: 1, transition: "transform 180ms ease, box-shadow 180ms ease", "&:hover": { transform: "translateY(-2px)", boxShadow: 3 }, "@media (prefers-reduced-motion: reduce)": { transition: "none", "&:hover": { transform: "none" } } }}>
      <CardContent sx={{ display: "flex", alignItems: "center", gap: 1.25, p: { xs: 1.5, sm: 2 }, "&:last-child": { pb: { xs: 1.5, sm: 2 } } }}>
        <Box component="div" sx={{ borderRadius: 2.5, p: 1, flexShrink: 0, ...tone }}>{icon}</Box>
        <Box component="div" sx={{ minWidth: 0 }}>
          <Box component="p" sx={{ fontSize: { xs: 11, sm: 12 }, lineHeight: 1.3, color: "text.secondary" }}>{label}</Box>
          <Box component="p" sx={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap", fontSize: { xs: 22, sm: 26 }, lineHeight: 1.25, fontWeight: 700 }}>{value}</Box>
        </Box>
      </CardContent>
    </Card>
  )
}
