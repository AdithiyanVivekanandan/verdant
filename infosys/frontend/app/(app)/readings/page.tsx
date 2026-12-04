"use client"

import Box from "@mui/material/Box"
import { useCallback, useEffect, useState } from "react"
import Link from "@/components/ui/link"
import { useTranslation } from "react-i18next"
import { AlertCircle, Droplets, FileDown, Plus } from "lucide-react"
import { api } from "@/lib/api"
import { enqueueOfflineAction } from "@/lib/offline-queue"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Select, SelectOption } from "@/components/ui/select"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { EmptyState } from "@/components/ui/empty-state"
import { formatDateTime } from "@/lib/utils"
import type { Field, Reading, Sensor } from "@/lib/types"

const STAGES = [
  { value: "Seedling", key: "registerField.stages.seedling" },
  { value: "Vegetative", key: "registerField.stages.vegetative" },
  { value: "Flowering", key: "registerField.stages.flowering" },
  { value: "Fruiting / Grain formation", key: "registerField.stages.fruiting" },
  { value: "Maturity", key: "registerField.stages.maturity" },
  { value: "Harvest", key: "registerField.stages.harvest" },
]

export default function ReadingsPage() {
  const { t, i18n } = useTranslation()
  const [fields, setFields] = useState<Field[]>([])
  const [sensors, setSensors] = useState<Sensor[]>([])
  const [readings, setReadings] = useState<Reading[]>([])
  const [selectedField, setSelectedField] = useState("")
  const [sensorId, setSensorId] = useState("")
  const [growthStage, setGrowthStage] = useState("Vegetative")
  const [moisture, setMoisture] = useState("")
  const [temperature, setTemperature] = useState("")
  const [recordedAt, setRecordedAt] = useState("")
  const [loading, setLoading] = useState(true)
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState("")
  const [success, setSuccess] = useState("")

  const loadFields = useCallback(async () => {
    setLoading(true)
    try {
      const data = await api.get<Field[]>("/api/v1/fields/")
      setFields(data)
      if (data.length > 0) {
        setSelectedField((prev) => prev || String(data[0].id))
      }
    } catch (err: any) {
      setError(err.message || t("errors.networkError"))
    } finally {
      setLoading(false)
    }
  }, [t])

  const loadSensors = useCallback(async (field: string) => {
    if (!field) { setSensors([]); setSensorId(""); return }
    try {
      const data = await api.get<Sensor[]>(`/api/v1/fields/${field}/sensors`)
      setSensors(data)
      setSensorId(data[0]?.id ? String(data[0].id) : "")
    } catch {
      setSensors([])
      setSensorId("")
    }
  }, [])

  const loadReadings = useCallback(async (field: string) => {
    try {
      const data = await api.get<Reading[]>(`/api/v1/sensors/?limit=100${field ? `&field_id=${field}` : ""}`)
      setReadings(data)
    } catch (err: any) {
      setError(err.message || t("errors.networkError"))
    }
  }, [t])

  useEffect(() => {
    loadFields()
    const now = new Date()
    now.setMinutes(now.getMinutes() - now.getTimezoneOffset())
    setRecordedAt(now.toISOString().slice(0, 16))
  }, [loadFields])

  useEffect(() => {
    if (selectedField) {
      loadSensors(selectedField)
      loadReadings(selectedField)
    } else {
      loadReadings("")
    }
  }, [selectedField, loadSensors, loadReadings])

  useEffect(() => {
    const field = fields.find((item) => String(item.id) === selectedField)
    if (field) setGrowthStage(field.growth_stage)
  }, [fields, selectedField])

  async function handleSubmit(event: React.FormEvent) {
    event.preventDefault()
    setError("")
    setSuccess("")
    const moistureValue = Number(moisture)
    const temperatureValue = temperature === "" ? null : Number(temperature)
    if (!selectedField) { setError(t("readings.validation.fieldRequired")); return }
    if (moisture === "" || Number.isNaN(moistureValue)) { setError(t("readings.validation.moistureRequired")); return }
    if (moistureValue < 0 || moistureValue > 100) { setError(t("readings.validation.moistureRange")); return }
    if (temperatureValue != null && (Number.isNaN(temperatureValue) || temperatureValue < -10 || temperatureValue > 60)) {
      setError(t("readings.validation.temperatureRange")); return
    }
    if (!recordedAt || Number.isNaN(new Date(recordedAt).getTime())) { setError(t("readings.validation.invalidDate")); return }
    setSubmitting(true)
    const payload = {
      field_id: Number(selectedField),
      sensor_id: sensorId ? Number(sensorId) : null,
      crop_growth_stage: growthStage,
      moisture_percentage: moistureValue,
      soil_temperature: temperatureValue,
      recorded_at: new Date(recordedAt).toISOString(),
      idempotency_key: `manual-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`,
    }

    if (typeof navigator !== "undefined" && !navigator.onLine) {
      await enqueueOfflineAction({
        userId: "current",
        endpoint: "/api/v1/sensors/",
        method: "POST",
        payload,
        label: `Moisture ${moistureValue}% on field #${selectedField}`,
      })
      setSuccess("Saved offline (pending sync). It will upload automatically when connection returns.")
      setMoisture("")
      setTemperature("")
      setSubmitting(false)
      return
    }

    try {
      await api.post("/api/v1/sensors/", payload)
      setSuccess(t("readings.success"))
      setMoisture("")
      setTemperature("")
      setRecordedAt(() => {
        const now = new Date()
        now.setMinutes(now.getMinutes() - now.getTimezoneOffset())
        return now.toISOString().slice(0, 16)
      })
      loadReadings(selectedField)
    } catch (err: any) {
      const detail = err?.body?.detail
      setError(typeof detail === "string" ? detail : Array.isArray(detail) ? detail[0]?.msg : t("errors.serverError"))
    } finally {
      setSubmitting(false)
    }
  }

  if (loading) return <Box component="p" sx={{"py":"40px","fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>{t("common.loading")}</Box>

  return (
    <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"24px"}}}>
      <Box component="header" sx={{"display":"flex","flexDirection":"column","justifyContent":"space-between","gap":"12px","sm":{"flexDirection":"row","alignItems":"end"}}}>
        <Box component="div">
          <Box component="h1" sx={{"fontSize":24,"fontWeight":700,"letterSpacing":"-.025em"}}>{t("readings.title")}</Box>
          <Box component="p" sx={{"mt":"4px","fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>{t("readings.subtitle")}</Box>
        </Box>
        {readings.length > 0 && (
          <Button variant="outline" asChild><Link href="/reports"><FileDown style={{"marginRight":"6px","height":"16px","width":"16px"}} aria-hidden="true" />{t("readings.history.exportCsv")}</Link></Button>
        )}
      </Box>

      {error && <Box component="div" role="alert" sx={{"borderRadius":"8px","borderColor":"var(--mui-palette-error-main)","borderWidth":1,"backgroundColor":"color-mix(in srgb, var(--mui-palette-error-main) 5%, transparent)","p":"16px","fontSize":14,"color":"var(--mui-palette-error-main)"}}>{error}</Box>}
      {success && <Box component="div" role="status" sx={{"borderRadius":"8px","borderColor":"color-mix(in srgb, var(--mui-palette-success-main) 40%, transparent)","borderWidth":1,"backgroundColor":"color-mix(in srgb, var(--mui-palette-success-main) 5%, transparent)","p":"16px","fontSize":14}}>{success}</Box>}

      {fields.length === 0 ? (
        <EmptyState
          icon={<Droplets style={{"height":"32px","width":"32px"}} />}
          title={t("fields.noData")}
          description={t("fields.noFieldsDescription")}
          action={<Button asChild><Link href="/fields/new">{t("fields.registerField")}</Link></Button>}
        />
      ) : (
        <Box component="div" sx={{"display":"grid","gap":"24px","lg":{"gridTemplateColumns":"repeat(3, minmax(0, 1fr))"}}}>
          <Card sx={{}}>
            <CardHeader><CardTitle sx={{"display":"flex","alignItems":"center","gap":"8px","fontSize":18}}><Plus style={{"height":"16px","width":"16px"}} aria-hidden="true" />{t("readings.sectionRecord")}</CardTitle></CardHeader>
            <CardContent>
              <Box component="form" onSubmit={handleSubmit} sx={{"& > :not(style) ~ :not(style)":{"marginTop":"16px"}}}>
                <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"6px"}}}>
                  <Label htmlFor="reading-field">{t("readings.selectField")}</Label>
                  <Select id="reading-field" required value={selectedField} onChange={(event) => setSelectedField(event.target.value)} sx={{"width":"100%"}}>
                    <SelectOption value="">{t("readings.selectFieldPlaceholder")}</SelectOption>
                    {fields.map((field) => <SelectOption key={field.id} value={field.id}>{field.field_name}</SelectOption>)}
                  </Select>
                </Box>

                <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"6px"}}}>
                  <Label htmlFor="reading-sensor">{t("readings.sensorId")}</Label>
                  <Select id="reading-sensor" value={sensorId} onChange={(event) => setSensorId(event.target.value)} sx={{"width":"100%"}}>
                    <SelectOption value="">{t("fields.card.noSensor")}</SelectOption>
                    {sensors.map((sensor) => <SelectOption key={sensor.id} value={sensor.id}>{sensor.sensor_identifier}</SelectOption>)}
                  </Select>
                  {sensors.length === 0 && <Box component="p" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{t("fieldDetail.noSensor")} {t("readings.manualAllowed")}</Box>}
                </Box>

                <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"6px"}}}>
                  <Label htmlFor="reading-stage">{t("readings.growthStage")}</Label>
                  <Select id="reading-stage" value={growthStage} onChange={(event) => setGrowthStage(event.target.value)} sx={{"width":"100%"}} required>
                    {STAGES.map((stage) => <SelectOption key={stage.value} value={stage.value}>{t(stage.key)}</SelectOption>)}
                  </Select>
                </Box>

                <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"6px"}}}>
                  <Label htmlFor="reading-moisture">{t("readings.moisture")}</Label>
                  <Input id="reading-moisture" type="number" inputMode="decimal" step="0.1" min="0" max="100" required value={moisture} onChange={(event) => setMoisture(event.target.value)} placeholder={t("readings.moisturePlaceholder")} />
                </Box>

                <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"6px"}}}>
                  <Label htmlFor="reading-temperature">{t("readings.temperature")}</Label>
                  <Input id="reading-temperature" type="number" inputMode="decimal" step="0.1" value={temperature} onChange={(event) => setTemperature(event.target.value)} placeholder={t("readings.temperaturePlaceholder")} />
                </Box>

                <Box component="div" sx={{"display":"grid","gridTemplateColumns":"repeat(2, minmax(0, 1fr))","gap":"12px"}}>
                  <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"6px"}}}>
                    <Label htmlFor="reading-date">{t("readings.recordedDate")}</Label>
                    <Input id="reading-date" type="date" required value={recordedAt.split("T")[0] || ""} onChange={(event) => setRecordedAt(`${event.target.value}T${(recordedAt.split("T")[1] || "").slice(0, 5)}`)} />
                  </Box>
                  <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"6px"}}}>
                    <Label htmlFor="reading-time">{t("readings.recordedTime")}</Label>
                    <Input id="reading-time" type="time" required value={(recordedAt.split("T")[1] || "").slice(0, 5)} onChange={(event) => setRecordedAt(`${recordedAt.split("T")[0]}T${event.target.value}`)} />
                  </Box>
                </Box>

                <Box component="p" sx={{"display":"flex","alignItems":"start","gap":"8px","fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
                  <AlertCircle style={{"marginTop":"2px","flexShrink":0}} aria-hidden="true" />
                  {t("readings.manualNotice")}
                </Box>
                <Button type="submit" loading={submitting} sx={{"width":"100%"}}>{t("readings.submitReading")}</Button>
              </Box>
            </CardContent>
          </Card>

          <Card sx={{}}>
            <CardHeader sx={{"flexDirection":"column","gap":"8px","sm":{"flexDirection":"row","alignItems":"center","justifyContent":"space-between"}}}>
              <CardTitle sx={{"fontSize":18}}>{t("readings.history.title")}</CardTitle>
              <Box component="p" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{t("readings.history.showingLatest")}</Box>
            </CardHeader>
            <CardContent>
              <Box component="div" sx={{"overflowX":"auto"}}>
                <Box component="table" sx={{"width":"100%","fontSize":14}}>
                  <Box component="thead">
                    <Box component="tr" sx={{"borderWidth":1,"borderColor":"var(--mui-palette-divider)"}}>
                      <Box component="th" scope="col" sx={{"pb":"8px","color":"var(--mui-palette-text-secondary)"}}>{t("readings.history.timestamp")}</Box>
                      <Box component="th" scope="col" sx={{"pb":"8px","color":"var(--mui-palette-text-secondary)"}}>{t("readings.history.field")}</Box>
                      <Box component="th" scope="col" sx={{"pb":"8px","color":"var(--mui-palette-text-secondary)"}}>{t("readings.history.sensorId")}</Box>
                      <Box component="th" scope="col" sx={{"pb":"8px","color":"var(--mui-palette-text-secondary)"}}>{t("readings.history.moisture")}</Box>
                      <Box component="th" scope="col" sx={{"pb":"8px","color":"var(--mui-palette-text-secondary)"}}>{t("readings.history.temperature")}</Box>
                      <Box component="th" scope="col" sx={{"pb":"8px","color":"var(--mui-palette-text-secondary)"}}>{t("readings.history.source")}</Box>
                    </Box>
                  </Box>
                  <Box component="tbody">
                    {readings.length === 0 ? (
                      <Box component="tr"><Box component="td" colSpan={6} sx={{"py":"32px","color":"var(--mui-palette-text-secondary)"}}>{t("readings.history.noReadings")}</Box></Box>
                    ) : readings.map((reading) => (
                      <Box component="tr" key={reading.id} sx={{"borderWidth":1,"borderColor":"color-mix(in srgb, var(--mui-palette-divider) 50%, transparent)"}}>
                        <Box component="td" sx={{"py":"8px"}}>{formatDateTime(reading.recorded_at, i18n.language)}</Box>
                        <Box component="td" sx={{"py":"8px"}}>{reading.field_name || "—"}</Box>
                        <Box component="td" sx={{"py":"8px"}}>{reading.sensor_identifier || t("common.unknown")}</Box>
                        <Box component="td" sx={{"py":"8px"}}>{reading.moisture_percentage}%</Box>
                        <Box component="td" sx={{"py":"8px"}}>{reading.soil_temperature == null ? "—" : `${reading.soil_temperature}°C`}</Box>
                        <Box component="td" sx={{"py":"8px"}}>{t(reading.source === "manual" ? "common.sourceManual" : "common.sourceSensor")}</Box>
                      </Box>
                    ))}
                  </Box>
                </Box>
              </Box>
            </CardContent>
          </Card>
        </Box>
      )}
    </Box>
  )
}
