"use client"

import Box from "@mui/material/Box"
import { useEffect, useState } from "react"
import Link from "@/components/ui/link"
import { useParams, useRouter } from "next/navigation"
import { useTranslation } from "react-i18next"
import {
  AlertCircle,
  CheckCircle2,
  ChevronLeft,
  Clock,
  Droplets,
  Edit,
  MapPin,
  Plus,
  Radio,
  Sprout,
  Thermometer,
  Trash2,
} from "lucide-react"
import { api } from "@/lib/api"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Select, SelectOption } from "@/components/ui/select"
import { Badge } from "@/components/ui/badge"
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { EmptyState } from "@/components/ui/empty-state"
import { FreshnessBadge, StatusBadge } from "@/components/fields/status-badge"
import { IrrigationIntelligenceCard } from "@/components/fields/irrigation-intelligence-card"
import { useRealtimeUpdates } from "@/hooks/useRealtimeUpdates"
import { FieldIntelligencePanel } from "@/components/fields/field-intelligence-panel"
import { GuidancePanel } from "@/components/guidance/guidance-panel"
import { WeatherCurrentCard } from "@/components/weather/weather-current"
import { ResponsiveLineChart } from "@/components/dashboard/moisture-chart"
import { ageLabel } from "@/lib/status"
import { formatDateTime } from "@/lib/utils"
import type { Field, FieldSummary, Guidance, Reading, Sensor, WeatherCurrent } from "@/lib/types"

const SENSOR_TYPES = ["Soil Moisture", "Soil Moisture + Temperature", "Multi-parameter"]

export default function FieldDetailPage() {
  const { t, i18n } = useTranslation()
  const router = useRouter()
  const params = useParams()
  const id = Number(params.id)
  const [field, setField] = useState<Field | null>(null)
  const [summary, setSummary] = useState<FieldSummary | null>(null)
  const [guidance, setGuidance] = useState<Guidance | null>(null)
  const [sensors, setSensors] = useState<Sensor[]>([])
  const [readings, setReadings] = useState<Reading[]>([])
  const [weather, setWeather] = useState<WeatherCurrent | null>(null)
  const [range, setRange] = useState<"24h" | "7d" | "30d">("7d")
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState("")
  const [deleteOpen, setDeleteOpen] = useState(false)
  const [deleting, setDeleting] = useState(false)
  const [created, setCreated] = useState(false)
  const [sensorForm, setSensorForm] = useState({ sensor_identifier: "", sensor_type: SENSOR_TYPES[0], installation_date: "" })
  const [sensorSaving, setSensorSaving] = useState(false)
  const [sensorMessage, setSensorMessage] = useState("")
  const [sensorError, setSensorError] = useState("")

  useEffect(() => {
    setCreated(new URLSearchParams(window.location.search).get("created") === "1")
  }, [])

  useEffect(() => {
    loadAll()
  }, [id, range])

  useRealtimeUpdates((ev) => {
    if (ev.event_type === "field_reading_updated" && Number(ev.field_id) === id) {
      loadAll()
    }
  })

  async function loadAll() {
    setLoading(true)
    setError("")
    try {
      const now = new Date()
      const start = new Date(now)
      if (range === "24h") start.setDate(start.getDate() - 1)
      else if (range === "7d") start.setDate(start.getDate() - 7)
      else start.setDate(start.getDate() - 30)
      const [f, summaries, g, s, r, w] = await Promise.all([
        api.get<Field>(`/api/v1/fields/${id}`),
        api.get<FieldSummary[]>("/api/v1/dashboard/fields").catch(() => []),
        api.get<Guidance>(`/api/v1/guidance/${id}`).catch(() => null),
        api.get<Sensor[]>(`/api/v1/fields/${id}/sensors`).catch(() => []),
        api.get<Reading[]>(`/api/v1/sensors/?field_id=${id}&start_date=${start.toISOString()}&end_date=${now.toISOString()}&limit=200`).catch(() => []),
        api.get<WeatherCurrent>(`/api/v1/weather/current/${id}`).catch(() => null),
      ])
      setField(f)
      setSummary(summaries.find((item) => item.id === id) || null)
      setGuidance(g)
      setSensors(s)
      setReadings(r)
      setWeather(w)
    } catch (err: any) {
      setError(err.message || t("errors.networkError"))
    } finally {
      setLoading(false)
    }
  }

  async function handleDelete() {
    setDeleting(true)
    try {
      await api.del(`/api/v1/fields/${id}`)
      router.push("/fields?deleted=1")
    } catch (err: any) {
      setError(err.message || t("errors.somethingWentWrong"))
      setDeleting(false)
    }
  }

  async function addSensor(event: React.FormEvent) {
    event.preventDefault()
    setSensorSaving(true)
    setSensorError("")
    setSensorMessage("")
    try {
      const sensor = await api.post<Sensor>(`/api/v1/fields/${id}/sensors`, {
        sensor_identifier: sensorForm.sensor_identifier.trim(),
        sensor_type: sensorForm.sensor_type,
        installation_date: sensorForm.installation_date || null,
      })
      setSensors((current) => [...current, sensor])
      setSensorForm({ sensor_identifier: "", sensor_type: SENSOR_TYPES[0], installation_date: "" })
      setSensorMessage(t("fieldDetail.sensorAdded"))
      loadAll()
    } catch (err: any) {
      setSensorError(typeof err?.body?.detail === "string" ? err.body.detail : t("errors.somethingWentWrong"))
    } finally {
      setSensorSaving(false)
    }
  }

  const latest = readings[0] || null
  const locale = i18n.language

  if (loading) {
    return <Box component="div" sx={{"py":"40px","fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>{t("common.loading")}</Box>
  }

  if (!field) {
    return (
      <EmptyState
        title={t("errors.notFound")}
        action={<Button asChild><Link href="/fields">{t("fieldDetail.backToFields")}</Link></Button>}
      />
    )
  }

  return (
    <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"24px"}}}>
      <Box component="div">
        <Link href="/fields" sx={{"mb":"8px","display":"inline-flex","alignItems":"center","gap":"4px","fontSize":14,"color":"var(--mui-palette-text-secondary)","&:hover":{"color":"var(--mui-palette-text-primary)"}}}>
          <ChevronLeft style={{"height":"16px","width":"16px"}} aria-hidden="true" />
          {t("fieldDetail.backToFields")}
        </Link>
        <Box component="div" sx={{"display":"flex","flexDirection":"column","justifyContent":"space-between","gap":"12px","sm":{"flexDirection":"row","alignItems":"start"}}}>
          <Box component="div">
            <Box component="div" sx={{"display":"flex","flexWrap":"wrap","alignItems":"center","gap":"8px"}}>
              <Box component="h1" sx={{"fontSize":24,"fontWeight":700,"letterSpacing":"-.025em"}}>{field.field_name}</Box>
              {summary && <StatusBadge status={summary.status} />}
            </Box>
            <Box component="p" sx={{"mt":"4px","display":"flex","flexWrap":"wrap","alignItems":"center","gap":"8px","fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>
              <Box component="span">{field.crop_type}</Box><Box component="span" aria-hidden="true">·</Box>
              <Box component="span">{field.area_acres} {t("common.acres")}</Box><Box component="span" aria-hidden="true">·</Box>
              <Box component="span" sx={{"display":"inline-flex","alignItems":"center","gap":"4px"}}><MapPin style={{}} aria-hidden="true" />{field.village || field.location}</Box>
            </Box>
          </Box>
          <Box component="div" sx={{"display":"flex","gap":"8px"}}>
            <Button variant="outline" size="sm" asChild>
              <Link href={`/fields/${id}/edit`}><Edit style={{"marginRight":"6px","height":"16px","width":"16px"}} aria-hidden="true" />{t("fieldDetail.editField")}</Link>
            </Button>
            <Button variant="ghost" size="sm" sx={{"color":"var(--mui-palette-error-main)"}} onClick={() => setDeleteOpen(true)}>
              <Trash2 style={{"marginRight":"6px","height":"16px","width":"16px"}} aria-hidden="true" />{t("fieldDetail.deleteField")}
            </Button>
          </Box>
        </Box>
      </Box>

      {created && (
        <Box component="div" role="status" sx={{"display":"flex","alignItems":"start","gap":"8px","borderRadius":"8px","borderColor":"color-mix(in srgb, var(--mui-palette-success-main) 40%, transparent)","borderWidth":1,"backgroundColor":"color-mix(in srgb, var(--mui-palette-success-main) 5%, transparent)","p":"12px","fontSize":14}}>
          <CheckCircle2 style={{"marginTop":"2px","height":"16px","width":"16px","color":"var(--mui-palette-success-main)"}} aria-hidden="true" />
          {t("registerField.created")}
        </Box>
      )}
      {error && <Box component="div" role="alert" sx={{"borderRadius":"8px","borderColor":"var(--mui-palette-error-main)","borderWidth":1,"backgroundColor":"color-mix(in srgb, var(--mui-palette-error-main) 5%, transparent)","p":"16px","fontSize":14,"color":"var(--mui-palette-error-main)"}}>{error}</Box>}

      <Box component="div" sx={{"display":"grid","gap":"16px","md":{"gridTemplateColumns":"repeat(3, minmax(0, 1fr))"}}}>
        <Card>
          <CardContent sx={{"p":"16px"}}>
            <Box component="p" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{t("fieldDetail.currentMoisture")}</Box>
            <Box component="p" sx={{"mt":"4px","fontSize":30,"fontWeight":700}}>{latest ? `${latest.moisture_percentage}%` : "—"}</Box>
            {summary && (
              <Box component="div" sx={{"mt":"8px","display":"flex","flexWrap":"wrap","alignItems":"center","gap":"6px"}}>
                <FreshnessBadge freshness={summary.freshness} />
                <Box component="span" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
                  {summary.age_hours == null ? t("freshness.missing") : ageLabel(t, summary.age_hours)}
                </Box>
              </Box>
            )}
          </CardContent>
        </Card>
        <Card>
          <CardContent sx={{"p":"16px"}}>
            <Box component="p" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{t("fieldDetail.latestTemperature")}</Box>
            <Box component="p" sx={{"mt":"4px","fontSize":30,"fontWeight":700}}>{latest?.soil_temperature == null ? "—" : `${latest.soil_temperature}°C`}</Box>
            <Box component="p" sx={{"mt":"8px","fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{latest ? formatDateTime(latest.recorded_at, locale) : t("common.noData")}</Box>
          </CardContent>
        </Card>
        <Card>
          <CardContent sx={{"p":"16px"}}>
            <Box component="p" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{t("guidance.targetBand")}</Box>
            <Box component="p" sx={{"mt":"4px","fontSize":30,"fontWeight":700}}>
              {summary?.threshold_low == null || summary.threshold_high == null ? "—" : `${summary.threshold_low}–${summary.threshold_high}%`}
            </Box>
            <Box component="p" sx={{"mt":"8px","fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{summary?.crop_band ? t("fieldDetail.cropBand") : t("fieldDetail.generalBand")}</Box>
          </CardContent>
        </Card>
      </Box>

      <Card>
        <CardHeader><CardTitle sx={{"fontSize":18}}>{t("fieldDetail.guidanceTitle")}</CardTitle></CardHeader>
        <CardContent>
          {guidance ? (
            <GuidancePanel guidance={guidance} headingLevel={3} />
          ) : (
            <Box component="p" sx={{"display":"flex","alignItems":"start","gap":"8px","fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>
              <AlertCircle style={{"marginTop":"2px","height":"16px","width":"16px"}} aria-hidden="true" />
              {t("guidance.unavailable")}
            </Box>
          )}
        </CardContent>
      </Card>

      <Box component="section" aria-labelledby="field-intelligence-heading" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"12px"}}}>
        <Box component="h2" id="field-intelligence-heading" sx={{"fontSize":18,"fontWeight":600}}>
          {t("fieldDetail.intelligence.title")}
        </Box>
        <FieldIntelligencePanel fieldId={id} fieldName={field.field_name} onChanged={loadAll} />
      </Box>

      <Box component="div" sx={{"display":"grid","gap":"16px","lg":{"gridTemplateColumns":"repeat(3, minmax(0, 1fr))"}}}>
        <Card sx={{}}>
          <CardHeader sx={{"flexDirection":"column","gap":"12px","sm":{"flexDirection":"row","alignItems":"center","justifyContent":"space-between"}}}>
            <CardTitle sx={{"fontSize":18}}>{t("fieldDetail.chart.title")}</CardTitle>
            <Box component="div" sx={{"display":"flex","gap":"4px"}} role="group" aria-label={t("fieldDetail.chart.rangeLabel")}>
              {(["24h", "7d", "30d"] as const).map((value) => (
                <Button key={value} variant={range === value ? "secondary" : "ghost"} size="sm" onClick={() => setRange(value)} aria-pressed={range === value}>
                  {t(`fieldDetail.chart.${value === "24h" ? "hours24" : value === "7d" ? "days7" : "days30"}`)}
                </Button>
              ))}
            </Box>
          </CardHeader>
          <CardContent>
            {readings.length === 0 ? (
              <EmptyState
                icon={<Droplets style={{"height":"32px","width":"32px"}} />}
                title={t("fieldDetail.noReadings")}
                description={t("fieldDetail.noReadingsDescription")}
                action={<Button asChild><Link href="/readings">{t("dashboard.addReading")}</Link></Button>}
              />
            ) : (
              <ResponsiveLineChart readings={readings} field={field} thresholdLow={summary?.threshold_low} thresholdHigh={summary?.threshold_high} />
            )}
          </CardContent>
        </Card>

        <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"16px"}}}>
          <Card>
            <CardHeader><CardTitle sx={{"fontSize":18}}>{t("fieldDetail.sensorHealth")}</CardTitle></CardHeader>
            <CardContent sx={{"& > :not(style) ~ :not(style)":{"marginTop":"12px"}}}>
              {sensors.length === 0 ? (
                <Box component="p" sx={{"fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>{t("fieldDetail.noSensor")}</Box>
              ) : (
                <Box component="ul" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"8px"}}}>
                  {sensors.map((sensor) => (
                    <Box component="li" key={sensor.id} sx={{"borderRadius":"6px","borderColor":"var(--mui-palette-divider)","borderWidth":1,"p":"12px"}}>
                      <Box component="p" sx={{"display":"flex","alignItems":"center","gap":"8px","fontSize":14,"fontWeight":500}}><Radio style={{"height":"16px","width":"16px","color":"var(--mui-palette-text-secondary)"}} aria-hidden="true" />{sensor.sensor_identifier}</Box>
                      <Box component="p" sx={{"mt":"4px","fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{sensor.sensor_type}</Box>
                    </Box>
                  ))}
                </Box>
              )}
              <Box component="dl" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"8px"},"borderWidth":1,"borderColor":"var(--mui-palette-divider)","pt":"12px","fontSize":14}}>
                <Box component="div" sx={{"display":"flex","justifyContent":"space-between","gap":"12px"}}><Box component="dt" sx={{"color":"var(--mui-palette-text-secondary)"}}>{t("fieldDetail.lastReading")}</Box><Box component="dd">{summary?.last_updated ? formatDateTime(summary.last_updated, locale) : t("freshness.missing")}</Box></Box>
                <Box component="div" sx={{"display":"flex","justifyContent":"space-between","gap":"12px"}}><Box component="dt" sx={{"color":"var(--mui-palette-text-secondary)"}}>{t("fieldDetail.dataFreshness")}</Box><Box component="dd">{summary ? <FreshnessBadge freshness={summary.freshness} /> : "—"}</Box></Box>
                <Box component="div" sx={{"display":"flex","justifyContent":"space-between","gap":"12px"}}><Box component="dt" sx={{"color":"var(--mui-palette-text-secondary)"}}>{t("common.source")}</Box><Box component="dd">{latest ? t(latest.source === "manual" ? "common.sourceManual" : "common.sourceSensor") : "—"}</Box></Box>
                <Box component="div" sx={{"display":"flex","justifyContent":"space-between","gap":"12px"}}><Box component="dt" sx={{"color":"var(--mui-palette-text-secondary)"}}>{t("fieldDetail.validation")}</Box><Box component="dd">{latest?.validation_status || "—"}</Box></Box>
                <Box component="div" sx={{"display":"flex","justifyContent":"space-between","gap":"12px"}}><Box component="dt" sx={{"color":"var(--mui-palette-text-secondary)"}}>{t("fieldDetail.ingestedAt")}</Box><Box component="dd">{latest ? formatDateTime(latest.ingested_at, locale) : "—"}</Box></Box>
              </Box>
              {sensors.length > 0 && summary?.status === "sensor_unavailable" && (
                <Box component="p" sx={{"display":"flex","alignItems":"start","gap":"8px","borderRadius":"6px","borderColor":"color-mix(in srgb, var(--mui-palette-warning-main) 40%, transparent)","borderWidth":1,"backgroundColor":"color-mix(in srgb, var(--mui-palette-warning-main) 10%, transparent)","p":"12px","fontSize":12}}>
                  <AlertCircle style={{"marginTop":"2px","height":"16px","width":"16px","flexShrink":0}} aria-hidden="true" />
                  {t("fieldDetail.sensorNoReadings")}
                </Box>
              )}
            </CardContent>
          </Card>

          <Card>
            <CardHeader><CardTitle sx={{"fontSize":18}}>{t("dashboard.weather.title")}</CardTitle></CardHeader>
            <CardContent>
              <WeatherCurrentCard weather={weather} fieldName={field.field_name} />
              <Link href={`/weather?field=${id}`} sx={{"mt":"12px","display":"inline-block","fontSize":14,"color":"var(--mui-palette-primary-main)","&:hover":{"textDecoration":"underline"}}}>{t("weather.viewForecast")}</Link>
            </CardContent>
          </Card>
        </Box>
      </Box>

      <Card>
        <CardHeader><CardTitle sx={{"fontSize":18}}>{t("fieldDetail.addSensor")}</CardTitle></CardHeader>
        <CardContent>
          {sensorMessage && <Box component="p" sx={{"mb":"12px","borderRadius":"6px","borderColor":"color-mix(in srgb, var(--mui-palette-success-main) 40%, transparent)","borderWidth":1,"backgroundColor":"color-mix(in srgb, var(--mui-palette-success-main) 5%, transparent)","p":"8px","fontSize":14}}>{sensorMessage}</Box>}
          {sensorError && <Box component="p" role="alert" sx={{"mb":"12px","borderRadius":"6px","borderColor":"color-mix(in srgb, var(--mui-palette-error-main) 40%, transparent)","borderWidth":1,"backgroundColor":"color-mix(in srgb, var(--mui-palette-error-main) 5%, transparent)","p":"8px","fontSize":14,"color":"var(--mui-palette-error-main)"}}>{sensorError}</Box>}
          <Box component="form" onSubmit={addSensor} sx={{"display":"grid","gap":"12px","sm":{"gridTemplateColumns":"repeat(4, minmax(0, 1fr))","alignItems":"end"}}}>
            <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"6px"}}}>
              <Label htmlFor="new-sensor-id">{t("registerField.sensorId")}</Label>
              <Input id="new-sensor-id" required value={sensorForm.sensor_identifier} onChange={(event) => setSensorForm({ ...sensorForm, sensor_identifier: event.target.value })} />
            </Box>
            <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"6px"}}}>
              <Label htmlFor="new-sensor-type">{t("registerField.sensorType")}</Label>
              <Select id="new-sensor-type" value={sensorForm.sensor_type} onChange={(event) => setSensorForm({ ...sensorForm, sensor_type: event.target.value })}>
                {SENSOR_TYPES.map((type) => <SelectOption key={type} value={type}>{type}</SelectOption>)}
              </Select>
            </Box>
            <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"6px"}}}>
              <Label htmlFor="new-sensor-date">{t("registerField.installationDate")}</Label>
              <Input id="new-sensor-date" type="date" value={sensorForm.installation_date} onChange={(event) => setSensorForm({ ...sensorForm, installation_date: event.target.value })} />
            </Box>
            <Button type="submit" loading={sensorSaving}><Plus style={{"marginRight":"6px","height":"16px","width":"16px"}} aria-hidden="true" />{t("fieldDetail.addSensorButton")}</Button>
          </Box>
        </CardContent>
      </Card>

      <Card>
        <CardHeader><CardTitle sx={{"fontSize":18}}>{t("fieldDetail.historyTable.title")}</CardTitle></CardHeader>
        <CardContent>
          <Box component="div" sx={{"overflowX":"auto"}}>
            <Box component="table" sx={{"width":"100%","fontSize":14}}>
              <Box component="thead">
                <Box component="tr" sx={{"borderWidth":1,"borderColor":"var(--mui-palette-divider)"}}>
                  <Box component="th" scope="col" sx={{"pb":"8px","color":"var(--mui-palette-text-secondary)"}}>{t("fieldDetail.historyTable.timestamp")}</Box>
                  <Box component="th" scope="col" sx={{"pb":"8px","color":"var(--mui-palette-text-secondary)"}}>{t("fieldDetail.historyTable.moisture")}</Box>
                  <Box component="th" scope="col" sx={{"pb":"8px","color":"var(--mui-palette-text-secondary)"}}>{t("fieldDetail.historyTable.temperature")}</Box>
                  <Box component="th" scope="col" sx={{"pb":"8px","color":"var(--mui-palette-text-secondary)"}}>{t("common.source")}</Box>
                  <Box component="th" scope="col" sx={{"pb":"8px","color":"var(--mui-palette-text-secondary)"}}>{t("fieldDetail.growthStage")}</Box>
                </Box>
              </Box>
              <Box component="tbody">
                {readings.length === 0 ? (
                  <Box component="tr"><Box component="td" colSpan={5} sx={{"py":"24px","color":"var(--mui-palette-text-secondary)"}}>{t("fieldDetail.historyTable.noReadings")}</Box></Box>
                ) : readings.map((reading) => (
                  <Box component="tr" key={reading.id} sx={{"borderWidth":1,"borderColor":"color-mix(in srgb, var(--mui-palette-divider) 50%, transparent)"}}>
                    <Box component="td" sx={{"py":"8px"}}>{formatDateTime(reading.recorded_at, locale)}</Box>
                    <Box component="td" sx={{"py":"8px"}}>{reading.moisture_percentage}%</Box>
                    <Box component="td" sx={{"py":"8px"}}>{reading.soil_temperature == null ? "—" : `${reading.soil_temperature}°C`}</Box>
                    <Box component="td" sx={{"py":"8px"}}>{t(reading.source === "manual" ? "common.sourceManual" : "common.sourceSensor")}</Box>
                    <Box component="td" sx={{"py":"8px"}}>{reading.growth_stage}</Box>
                  </Box>
                ))}
              </Box>
            </Box>
          </Box>
        </CardContent>
      </Card>

      <IrrigationIntelligenceCard fieldId={id} />

      <Card>
        <CardHeader><CardTitle sx={{"fontSize":18}}>{t("fieldDetail.detailsTitle")}</CardTitle></CardHeader>
        <CardContent sx={{"display":"grid","gap":"12px","fontSize":14,"sm":{"gridTemplateColumns":"repeat(2, minmax(0, 1fr))"}}}>
          <Detail icon={<MapPin style={{"height":"16px","width":"16px"}} aria-hidden="true" />} label={t("fieldDetail.location")} value={field.location} />
          <Detail icon={<MapPin style={{"height":"16px","width":"16px"}} aria-hidden="true" />} label={t("fieldDetail.villageDistrict")} value={[field.village, field.district, field.state].filter(Boolean).join(", ") || "—"} />
          <Detail icon={<Clock style={{"height":"16px","width":"16px"}} aria-hidden="true" />} label={t("fieldDetail.sowingDate")} value={field.sowing_date ? formatDateTime(field.sowing_date, locale) : "—"} />
          <Detail icon={<Sprout style={{"height":"16px","width":"16px"}} aria-hidden="true" />} label={t("fieldDetail.growthStage")} value={field.growth_stage} />
          <Detail icon={<Thermometer style={{"height":"16px","width":"16px"}} aria-hidden="true" />} label={t("fieldDetail.soilType")} value={field.soil_type} />
          <Detail icon={<Droplets style={{"height":"16px","width":"16px"}} aria-hidden="true" />} label={t("settings.areaUnit")} value={`${field.area_acres} ${t("common.acres")}`} />
        </CardContent>
      </Card>

      {deleteOpen && (
        <Dialog role="alertdialog" aria-modal={true} aria-labelledby="delete-title">
          <DialogContent>
            <DialogHeader>
              <DialogTitle id="delete-title">{t("fieldDetail.deleteTitle")}</DialogTitle>
              <DialogDescription>{t("fieldDetail.deleteConfirm")}</DialogDescription>
            </DialogHeader>
            <Box component="div" sx={{"mt":"16px","display":"flex","justifyContent":"end","gap":"8px"}}>
              <Button variant="outline" onClick={() => setDeleteOpen(false)}>{t("common.cancel")}</Button>
              <Button variant="destructive" loading={deleting} onClick={handleDelete}>{t("common.delete")}</Button>
            </Box>
          </DialogContent>
        </Dialog>
      )}
    </Box>
  )
}

function Detail({ icon, label, value }: { icon: React.ReactNode; label: string; value: string }) {
  return (
    <Box component="div" sx={{"display":"flex","alignItems":"start","gap":"8px","borderWidth":1,"borderColor":"color-mix(in srgb, var(--mui-palette-divider) 60%, transparent)","pb":"8px"}}>
      <Box component="span" sx={{"mt":"2px","color":"var(--mui-palette-text-secondary)"}}>{icon}</Box>
      <Box component="div"><Box component="dt" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{label}</Box><Box component="dd" sx={{"fontWeight":500}}>{value}</Box></Box>
    </Box>
  )
}
