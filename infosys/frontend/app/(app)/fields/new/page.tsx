"use client"

import Box from "@mui/material/Box"
import { useEffect, useState } from "react"
import { useRouter } from "next/navigation"
import { useTranslation } from "react-i18next"
import { Barcode, CheckCircle2, ChevronLeft, Leaf, MapPin, Sprout } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Select, SelectOption } from "@/components/ui/select"
import { Separator } from "@/components/ui/separator"
import { Card, CardContent } from "@/components/ui/card"
import { api } from "@/lib/api"
import type { Field, Profile } from "@/lib/types"

const CROPS = [
  { value: "Rice", label: "registerField.crops.rice" },
  { value: "Wheat", label: "registerField.crops.wheat" },
  { value: "Maize", label: "registerField.crops.maize" },
  { value: "Cotton", label: "registerField.crops.cotton" },
  { value: "Sugarcane", label: "registerField.crops.sugarcane" },
  { value: "Tomato", label: "registerField.crops.tomato" },
  { value: "Ragi", label: "registerField.crops.ragi" },
  { value: "Other", label: "registerField.crops.other" },
]

const SOILS = [
  { value: "Red soil", label: "registerField.soils.red" },
  { value: "Black soil", label: "registerField.soils.black" },
  { value: "Loamy soil", label: "registerField.soils.loamy" },
  { value: "Sandy soil", label: "registerField.soils.sandy" },
  { value: "Clay soil", label: "registerField.soils.clay" },
  { value: "Other", label: "registerField.soils.other" },
]

const STAGES = [
  { value: "Seedling", label: "registerField.stages.seedling" },
  { value: "Vegetative", label: "registerField.stages.vegetative" },
  { value: "Flowering", label: "registerField.stages.flowering" },
  { value: "Fruiting / Grain formation", label: "registerField.stages.fruiting" },
  { value: "Maturity", label: "registerField.stages.maturity" },
  { value: "Harvest", label: "registerField.stages.harvest" },
]

const SENSOR_TYPES = [
  { value: "Soil Moisture", label: "registerField.sensorTypes.moisture" },
  { value: "Soil Moisture + Temperature", label: "registerField.sensorTypes.moistureTemperature" },
  { value: "Multi-parameter", label: "registerField.sensorTypes.multiparameter" },
]

function apiError(err: any, fallback: string): string {
  const detail = err?.body?.detail
  if (typeof detail === "string") return detail
  if (Array.isArray(detail) && detail[0]?.msg) return detail[0].msg
  return err?.message || fallback
}

export default function RegisterFieldPage() {
  const { t } = useTranslation()
  const router = useRouter()
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState("")
  const [created, setCreated] = useState<Field | null>(null)
  const [sensorWarning, setSensorWarning] = useState("")
  const [sensorAdded, setSensorAdded] = useState(false)

  const [form, setForm] = useState({
    field_name: "",
    farmer_name: "",
    location: "",
    village: "",
    district: "",
    state: "",
    latitude: "",
    longitude: "",
    area_acres: "",
    crop_type: "Rice",
    soil_type: "Loamy soil",
    growth_stage: "Seedling",
    sowing_date: "",
    sensor_identifier: "",
    sensor_type: "Soil Moisture",
    installation_date: "",
  })

  useEffect(() => {
    api.get<Profile>("/api/v1/auth/me")
      .then((profile) => setForm((current) => ({ ...current, farmer_name: current.farmer_name || profile.full_name })))
      .catch(() => undefined)
  }, [])

  const handleSubmit = async (event: React.FormEvent) => {
    event.preventDefault()
    setError("")
    setSensorWarning("")
    setLoading(true)
    try {
      const field = await api.post<Field>("/api/v1/fields/", {
        field_name: form.field_name,
        farmer_name: form.farmer_name,
        location: form.location,
        village: form.village || null,
        district: form.district || null,
        state: form.state || null,
        latitude: form.latitude ? parseFloat(form.latitude) : null,
        longitude: form.longitude ? parseFloat(form.longitude) : null,
        area_acres: parseFloat(form.area_acres),
        crop_type: form.crop_type,
        soil_type: form.soil_type,
        growth_stage: form.growth_stage,
        sowing_date: form.sowing_date || null,
      })
      setCreated(field)
      if (form.sensor_identifier.trim()) {
        try {
          await api.post(`/api/v1/fields/${field.id}/sensors`, {
            sensor_identifier: form.sensor_identifier.trim(),
            sensor_type: form.sensor_type,
            installation_date: form.installation_date || null,
          })
          setSensorAdded(true)
        } catch (sensorError: any) {
          setSensorWarning(apiError(sensorError, t("registerField.sensorSaveFailed")))
        }
      }
    } catch (err: any) {
      setError(apiError(err, t("errors.serverError")))
    } finally {
      setLoading(false)
    }
  }

  if (created) {
    return (
      <Box component="div" sx={{"mx":"auto","& > :not(style) ~ :not(style)":{"marginTop":"16px"}}}>
        <Card>
          <CardContent sx={{"& > :not(style) ~ :not(style)":{"marginTop":"16px"},"p":"24px"}}>
            <CheckCircle2 style={{"marginInline":"auto","height":"40px","width":"40px","color":"var(--mui-palette-success-main)"}} aria-hidden="true" />
            <Box component="h1" sx={{"fontSize":24,"fontWeight":700}}>{t("registerField.confirmationTitle")}</Box>
            <Box component="p" sx={{"fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>
              {t("registerField.confirmationBody", { field: created.field_name })}
            </Box>
            {form.sensor_identifier.trim() && (
              <Box component="p" sx={{ borderRadius: 2, border: 1, p: 1.5, fontSize: "0.875rem", borderColor: sensorAdded ? "success.main" : "warning.main", bgcolor: sensorAdded ? "success.light" : "warning.light" }}>
                {sensorAdded ? t("registerField.sensorAdded", { sensor: form.sensor_identifier.trim() }) : sensorWarning}
              </Box>
            )}
            <Box component="div" sx={{"display":"flex","flexDirection":"column","justifyContent":"center","gap":"8px","sm":{"flexDirection":"row"}}}>
              <Button onClick={() => router.push(`/fields/${created.id}?created=1`)}>{t("registerField.openField")}</Button>
              <Button variant="outline" onClick={() => router.push("/readings")}>{t("registerField.addFirstReading")}</Button>
              <Button variant="ghost" onClick={() => router.push("/fields/new")}>{t("registerField.addAnother")}</Button>
            </Box>
          </CardContent>
        </Card>
      </Box>
    )
  }

  return (
    <Box component="div" sx={{"mx":"auto","& > :not(style) ~ :not(style)":{"marginTop":"24px"}}}>
      <Box component="div">
        <Box component="button"
          type="button"
          onClick={() => router.push("/fields")}
          sx={{"mb":"8px","display":"inline-flex","alignItems":"center","gap":"4px","fontSize":14,"color":"var(--mui-palette-text-secondary)","&:hover":{"color":"var(--mui-palette-text-primary)"}}}
        >
          <ChevronLeft style={{"height":"16px","width":"16px"}} aria-hidden="true" />
          {t("fieldDetail.backToFields")}
        </Box>
        <Box component="h1" sx={{"fontSize":24,"fontWeight":700,"letterSpacing":"-.025em"}}>{t("registerField.title")}</Box>
        <Box component="p" sx={{"mt":"4px","fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>{t("registerField.subtitle")}</Box>
      </Box>

      {error && <Box component="div" role="alert" sx={{"borderRadius":"8px","borderColor":"var(--mui-palette-error-main)","borderWidth":1,"backgroundColor":"color-mix(in srgb, var(--mui-palette-error-main) 5%, transparent)","p":"16px","fontSize":14,"color":"var(--mui-palette-error-main)"}}>{error}</Box>}

      <Box component="form" onSubmit={handleSubmit} sx={{"& > :not(style) ~ :not(style)":{"marginTop":"24px"}}}>
        <Section icon={<MapPin style={{"height":"20px","width":"20px"}} />} title={t("registerField.sectionIdentification")}>
          <Box component="p" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{t("registerField.requiredHint")}</Box>
          <Box component="div" sx={{"display":"grid","gap":"16px","md":{"gridTemplateColumns":"repeat(2, minmax(0, 1fr))"}}}>
            <Field label={t("registerField.fieldName")} id="field_name" value={form.field_name} onChange={(v) => setForm({ ...form, field_name: v })} placeholder={t("registerField.fieldNamePlaceholder")} required />
            <Field label={t("registerField.farmerName")} id="farmer_name" value={form.farmer_name} onChange={(v) => setForm({ ...form, farmer_name: v })} required />
          </Box>
          <Field label={t("registerField.location")} id="location" value={form.location} onChange={(v) => setForm({ ...form, location: v })} required hint={t("registerField.locationHint")} />
          <Box component="div" sx={{"display":"grid","gap":"16px","md":{"gridTemplateColumns":"repeat(3, minmax(0, 1fr))"}}}>
            <Field label={t("registerField.village")} id="village" value={form.village} onChange={(v) => setForm({ ...form, village: v })} optional />
            <Field label={t("registerField.district")} id="district" value={form.district} onChange={(v) => setForm({ ...form, district: v })} optional />
            <Field label={t("registerField.state")} id="state" value={form.state} onChange={(v) => setForm({ ...form, state: v })} optional />
          </Box>
          <Box component="div" sx={{"display":"grid","gap":"16px","md":{"gridTemplateColumns":"repeat(2, minmax(0, 1fr))"}}}>
            <Field label={t("registerField.latitude")} id="latitude" type="number" step="any" value={form.latitude} onChange={(v) => setForm({ ...form, latitude: v })} optional hint={t("registerField.coordinatesHint")} />
            <Field label={t("registerField.longitude")} id="longitude" type="number" step="any" value={form.longitude} onChange={(v) => setForm({ ...form, longitude: v })} optional />
          </Box>
        </Section>

        <Section icon={<Leaf style={{"height":"20px","width":"20px"}} />} title={t("registerField.sectionAgriculture")}>
          <Box component="div" sx={{"display":"grid","gap":"16px","md":{"gridTemplateColumns":"repeat(3, minmax(0, 1fr))"}}}>
            <FieldSelect label={t("registerField.cropType")} id="crop_type" value={form.crop_type} onChange={(v) => setForm({ ...form, crop_type: v })} options={CROPS} />
            <FieldSelect label={t("registerField.soilType")} id="soil_type" value={form.soil_type} onChange={(v) => setForm({ ...form, soil_type: v })} options={SOILS} />
            <FieldSelect label={t("registerField.growthStage")} id="growth_stage" value={form.growth_stage} onChange={(v) => setForm({ ...form, growth_stage: v })} options={STAGES} />
          </Box>
          <Box component="div" sx={{"display":"grid","gap":"16px","md":{"gridTemplateColumns":"repeat(2, minmax(0, 1fr))"}}}>
            <Field label={t("registerField.areaAcres")} id="area_acres" type="number" step="0.01" min="0.01" value={form.area_acres} onChange={(v) => setForm({ ...form, area_acres: v })} required />
            <Field label={t("registerField.sowingDate")} id="sowing_date" type="date" value={form.sowing_date} onChange={(v) => setForm({ ...form, sowing_date: v })} />
          </Box>
        </Section>

        <Section icon={<Barcode style={{"height":"20px","width":"20px"}} />} title={t("registerField.sectionSensor")}>
          <Box component="p" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{t("registerField.sensorOptionalHint")}</Box>
          <Box component="div" sx={{"display":"grid","gap":"16px","md":{"gridTemplateColumns":"repeat(3, minmax(0, 1fr))"}}}>
            <Field label={t("registerField.sensorId")} id="sensor_identifier" value={form.sensor_identifier} onChange={(v) => setForm({ ...form, sensor_identifier: v })} optional hint={t("registerField.sensorIdHint")} />
            <FieldSelect label={t("registerField.sensorType")} id="sensor_type" value={form.sensor_type} onChange={(v) => setForm({ ...form, sensor_type: v })} options={SENSOR_TYPES} />
            <Field label={t("registerField.installationDate")} id="installation_date" type="date" value={form.installation_date} onChange={(v) => setForm({ ...form, installation_date: v })} optional />
          </Box>
        </Section>

        <Box component="div" sx={{"display":"flex","flexDirection":"column-reverse","justifyContent":"end","gap":"12px","pt":"8px","sm":{"flexDirection":"row"}}}>
          <Button type="button" variant="outline" onClick={() => router.push("/fields")}>{t("common.cancel")}</Button>
          <Button type="submit" loading={loading}>
            <Sprout style={{"marginRight":"6px","height":"16px","width":"16px"}} aria-hidden="true" />
            {t("registerField.registerField")}
          </Button>
        </Box>
      </Box>
    </Box>
  )
}

function Section({ icon, title, children }: { icon: React.ReactNode; title: string; children: React.ReactNode }) {
  return (
    <Box component="section" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"16px"},"borderRadius":"8px","borderColor":"var(--mui-palette-divider)","borderWidth":1,"backgroundColor":"var(--mui-palette-background-paper)","p":"16px","sm":{"p":"24px"}}}>
      <Box component="div" sx={{"display":"flex","alignItems":"center","gap":"8px"}}>
        <Box component="div" sx={{"display":"flex","height":"32px","width":"32px","alignItems":"center","justifyContent":"center","borderRadius":"6px","backgroundColor":"color-mix(in srgb, var(--mui-palette-primary-main) 10%, transparent)","color":"var(--mui-palette-primary-main)"}}>{icon}</Box>
        <Box component="h2" sx={{"fontWeight":600}}>{title}</Box>
      </Box>
      <Separator />
      {children}
    </Box>
  )
}

function Field({ label, id, value, onChange, type = "text", placeholder, required, optional, step, min, hint }: { label: string; id: string; value: string; onChange: (val: string) => void; type?: string; placeholder?: string; required?: boolean; optional?: boolean; step?: string; min?: string; hint?: string }) {
  const { t } = useTranslation()
  return (
    <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"6px"}}}>
      <Label htmlFor={id}>
        {label} {optional && <Box component="span" sx={{"fontWeight":400,"color":"var(--mui-palette-text-secondary)"}}>({t("common.optional")})</Box>}
      </Label>
      <Input id={id} type={type} step={step} min={min} required={required} placeholder={placeholder} value={value} onChange={(event) => onChange(event.target.value)} sx={{"width":"100%"}} />
      {hint && <Box component="p" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{hint}</Box>}
    </Box>
  )
}

function FieldSelect({ label, id, value, onChange, options }: { label: string; id: string; value: string; onChange: (val: string) => void; options: { value: string; label: string }[] }) {
  const { t } = useTranslation()
  return (
    <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"6px"}}}>
      <Label htmlFor={id}>{label}</Label>
      <Select id={id} value={value} onChange={(event) => onChange(event.target.value)} sx={{"width":"100%"}}>
        {options.map((option) => <SelectOption key={option.value} value={option.value}>{t(option.label)}</SelectOption>)}
      </Select>
    </Box>
  )
}
