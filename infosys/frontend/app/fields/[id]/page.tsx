"use client"

import React, { useCallback, useEffect, useState } from "react"
import Link from "next/link"
import { useParams, useRouter } from "next/navigation"
import { CropCycleCard } from "@/components/CropCycleCard"
import { useI18n } from "@/lib/i18n"
import { AppShell } from "@/components/AppShell"
import { MoistureRangeBar } from "@/components/MoistureRangeBar"
import { RainMoistureChart, HistoryReadingPoint, HistoryWeatherPoint } from "@/components/RainMoistureChart"
import { FieldAlertConfigCard } from "@/components/FieldAlertConfigCard"
import { PageHeader } from "@/components/ui/PageHeader"
import { CardSkeleton } from "@/components/ui/Skeleton"
import { ConfirmDialog } from "@/components/ui/ConfirmDialog"
import { EmptyState } from "@/components/ui/EmptyState"
import { useToast } from "@/components/ui/Toast"
import { api, getAuthToken } from "@/lib/api"
import {
  Sprout,
  FlaskConical,
  ImagePlus,
  TrendingUp,
  Droplets,
  ShieldAlert,
  CheckCircle2,
  Gauge,
  Play,
  Square,
} from "lucide-react"

export default function FieldDetailPage() {
  const { t } = useI18n()
  const params = useParams()
  const router = useRouter()
  const toast = useToast()
  const id = String(params?.id || "")
  const [deleteOpen, setDeleteOpen] = useState(false)
  const [deleting, setDeleting] = useState(false)

  const [field, setField] = useState<any>(null)
  const [guidance, setGuidance] = useState<any>(null)
  const [prediction, setPrediction] = useState<any>(null)
  const [mlSchedule, setMlSchedule] = useState<any>(null)
  const [nextCrop, setNextCrop] = useState<any>(null)
  const [hydraulics, setHydraulics] = useState<any>(null)
  const [history, setHistory] = useState<{ readings: HistoryReadingPoint[]; weather: HistoryWeatherPoint[] } | null>(null)

  const [hydForm, setHydForm] = useState({
    irrigation_method: "drip",
    pipe_diameter_mm: "50",
    distance_from_motor_m: "120",
    motor_hp: "3",
    target_depth_mm: "4",
  })
  const [motorStatusMsg, setMotorStatusMsg] = useState("")

  const [phInput, setPhInput] = useState("")
  const [phMsg, setPhMsg] = useState("")
  const [symptoms, setSymptoms] = useState("")
  const [diagResult, setDiagResult] = useState<any>(null)
  const [uploadingPhoto, setUploadingPhoto] = useState(false)
  const [irrLitres, setIrrLitres] = useState("")
  const [irrMsg, setIrrMsg] = useState("")
  const [loading, setLoading] = useState(true)

  const loadAll = useCallback(async () => {
    if (!id) return
    try {
      const [f, g, p, nc, h, hyd] = await Promise.all([
        api.get(`/api/v1/fields/${id}`),
        api.get(`/api/v1/guidance/${id}`).catch(() => null),
        api.get(`/api/v1/irrigation/predictions/${id}`).catch(() => null),
        api.get(`/api/v1/agronomy/next-crop/${id}`).catch(() => null),
        api.get<any>(`/api/v1/weather/history/${id}?hours=120`).catch(() => null),
        api.get<any>(`/api/v1/fields/${id}/hydraulics`).catch(() => null),
      ])
      setField(f)
      setGuidance(g)
      setPrediction(p)
      setNextCrop(nc)
      setHistory(h)
      if (hyd) {
        setHydraulics(hyd)
        setHydForm({
          irrigation_method: hyd.irrigation_method || "drip",
          pipe_diameter_mm: String(hyd.pipe_diameter_mm ?? 50),
          distance_from_motor_m: String(hyd.distance_from_motor_m ?? 120),
          motor_hp: String(hyd.motor_hp ?? 3),
          target_depth_mm: String(hyd.target_depth_mm ?? 4),
        })
      }
    } finally {
      setLoading(false)
    }
  }, [id])

  useEffect(() => {
    loadAll()
  }, [loadAll])

  async function runMlSchedule() {
    const res = await api.post(`/api/v1/irrigation/ml/schedule/${id}`, {})
    setMlSchedule(res)
  }

  async function saveHydraulics(e: React.FormEvent) {
    e.preventDefault()
    setMotorStatusMsg("")
    const res = await api.put<any>(`/api/v1/fields/${id}/hydraulics`, {
      irrigation_method: hydForm.irrigation_method,
      pipe_diameter_mm: Number(hydForm.pipe_diameter_mm) || 50,
      distance_from_motor_m: Number(hydForm.distance_from_motor_m) || 120,
      motor_hp: Number(hydForm.motor_hp) || 3,
      target_depth_mm: Number(hydForm.target_depth_mm) || 4,
    })
    setHydraulics(res)
    setMotorStatusMsg("Pipe & motor specs updated.")
  }

  async function saveSoilPh(e: React.FormEvent) {
    e.preventDefault()
    if (!phInput) return
    setPhMsg("")
    await api.post(`/api/v1/fields/${id}/soil-analyses`, { ph: Number(phInput) })
    setPhInput("")
    setPhMsg("Soil pH saved.")
    loadAll()
  }

  async function runVisionDiagnose(e: React.FormEvent) {
    e.preventDefault()
    const res = await api.post("/api/v1/vision/diagnose", {
      field_id: Number(id),
      crop_type: field?.crop_type || "Tomato",
      symptoms,
    })
    setDiagResult(res)
  }

  async function handleLeafPhotoUpload(e: React.ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0]
    if (!file) return
    e.target.value = ""
    setUploadingPhoto(true)
    try {
      const form = new FormData()
      form.append("file", file)
      form.append("field_id", id)
      form.append("crop_type", field?.crop_type || "Tomato")
      form.append("symptoms", symptoms)
      const token = getAuthToken()
      const res = await fetch("/api/v1/vision/diagnose-upload", {
        method: "POST",
        headers: token ? { Authorization: `Bearer ${token}` } : {},
        body: form,
      })
      if (res.ok) {
        setDiagResult(await res.json())
      }
    } finally {
      setUploadingPhoto(false)
    }
  }

  async function logIrrigation(e: React.FormEvent) {
    e.preventDefault()
    setIrrMsg("")
    await api.post("/api/v1/irrigation/events", {
      field_id: Number(id),
      water_volume_litres: irrLitres ? Number(irrLitres) : null,
      application_method: hydForm.irrigation_method,
    })
    setIrrLitres("")
    setIrrMsg("Irrigation logged.")
    loadAll()
  }

  async function handleDelete() {
    setDeleting(true)
    try {
      await api.del(`/api/v1/fields/${id}`)
      toast.success(t("field.deleted"))
      router.push("/fields")
    } catch (err: any) {
      toast.error(err?.message || "Could not delete field.")
      setDeleting(false)
      setDeleteOpen(false)
    }
  }

  const gs = nextCrop?.growth_stage
  const phInfo = nextCrop?.soil_ph

  return (
    <AppShell>
      {loading ? (
        <div className="space-y-4">
          <CardSkeleton lines={2} />
          <CardSkeleton lines={4} />
          <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
            <CardSkeleton lines={4} />
            <CardSkeleton lines={4} />
          </div>
        </div>
      ) : !field ? (
        <EmptyState
          title={t("field.absent")}
          description={t("field.absentHint")}
          actionLabel="Back to Fields"
          actionHref="/fields"
        />
      ) : (
        <div className="space-y-5">
          <PageHeader
            title={field.field_name}
            subtitle={`${field.crop_type} · ${field.soil_type} · ${gs?.current_stage || field.growth_stage} · ${field.area_acres} acres`}
            backHref="/fields"
            backLabel="All Fields"
            actions={
              <>
                <Link href="/readings" className="v-btn-secondary min-h-[40px] py-2 px-3 text-[13px]">{t("field.logReading")} </Link>
                <Link href={`/fields/${id}/edit`} className="v-btn-secondary min-h-[40px] py-2 px-3 text-[13px]">{t("field.edit")} </Link>
                <button
                  type="button"
                  onClick={() => setDeleteOpen(true)}
                  className="min-h-[40px] px-3 py-2 rounded-lg border border-[var(--status-danger-text)]/40 text-[var(--status-danger-text)] text-[13px] font-medium hover:bg-[var(--status-danger-bg)]/40 transition-colors"
                >{t("field.delete")} </button>
              </>
            }
          />

          {/* 5-Day (120h) Moisture & Bright Rain Chart */}
          {history && (history.readings.length > 0 || history.weather.length > 0) && (
            <div className="v-card p-5 space-y-2">
              <h2 className="text-[16px] font-semibold">{t("field.history")}</h2>
              <RainMoistureChart
                readings={history.readings}
                weather={history.weather}
                thresholdLow={guidance?.threshold_low}
                thresholdHigh={guidance?.threshold_high}
                height={270}
              />
            </div>
          )}

          {/* ML Irrigation Optimizer & Plant Disease Detection (1 col on phone, 2 square-like cols on laptop) */}
          <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
            {/* Square 1: Irrigation Guidance & ML Optimizer */}
            <div className="v-card p-5 flex flex-col justify-between space-y-3">
              <div className="space-y-3">
                <div className="flex items-center justify-between gap-2">
                  <span className="font-semibold text-[15px] flex items-center gap-2">
                    <Droplets size={17} className="text-[var(--accent)]" />{t("field.optimizer")} </span>
                  <button type="button" onClick={runMlSchedule} className="v-btn-primary py-1.5 px-3 text-[12px]">{t("field.optimize")} </button>
                </div>

                {guidance && (
                  <>
                    <div className="text-[14px] font-medium text-[var(--text-primary)]">{guidance.summary}</div>
                    <MoistureRangeBar
                      moisture={guidance.current_moisture ?? null}
                      low={guidance.threshold_low}
                      high={guidance.threshold_high}
                    />
                  </>
                )}

                {mlSchedule && (
                  <div className="p-3 rounded-xl bg-[var(--accent-soft)] text-[13px] space-y-0.5">
                    <div className="font-semibold capitalize text-[var(--accent)]">
                      {mlSchedule.recommended_litres == null ? t("field.noSchedule") : `${mlSchedule.action} · ${Math.round(mlSchedule.recommended_litres).toLocaleString()} L (${mlSchedule.recommended_irrigation_mm} mm)`}
                    </div>
                    <div className="text-[12px] text-[var(--text-secondary)]">
                      {mlSchedule.recommended_window ? `Window ${mlSchedule.recommended_window} (${mlSchedule.model_name})` : mlSchedule.reason}
                    </div>
                  </div>
                )}
              </div>

              {prediction && (
                <div className="pt-2 border-t border-[var(--border-hairline)] text-[13px] flex items-center justify-between">
                  <span className="text-[var(--text-muted)]">{t("field.forecast")}</span>
                  <span className="mono font-semibold">
                    {prediction.predicted_moisture == null ? prediction.reason : `${prediction.current_moisture}% → ${prediction.predicted_moisture}%`}
                  </span>
                </div>
              )}
            </div>

            {/* Square 2: Plant Disease ML Detection */}
            <div className="v-card p-5 flex flex-col justify-between space-y-3">
              <div className="space-y-3">
                <div className="font-semibold text-[15px] flex items-center gap-2">
                  <ImagePlus size={17} className="text-[var(--accent)]" />{t("field.leafScan")} </div>

                <div className="flex flex-col gap-2.5">
                  <label className="v-btn-primary cursor-pointer justify-center py-2.5">
                    <ImagePlus size={15} />
                    <span>{uploadingPhoto ? "Scanning..." : t("field.leafUpload")}</span>
                    <input type="file" accept="image/*" onChange={handleLeafPhotoUpload} className="hidden" />
                  </label>
                  <form onSubmit={runVisionDiagnose} className="flex gap-2">
                    <input
                      className="v-input flex-1 py-2 text-[13px]"
                      placeholder={t("field.leafSymptoms")}
                      value={symptoms}
                      onChange={(e) => setSymptoms(e.target.value)}
                    />
                    <button type="submit" className="v-btn-secondary py-2 px-3 text-[12.5px]">{t("field.check")} </button>
                  </form>
                </div>
              </div>

              {diagResult ? (
                <div className="p-3 rounded-xl bg-[var(--bg-raised)] border border-[var(--border-hairline)] space-y-1">
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-semibold text-[13.5px] flex items-center gap-1.5">
                      {String(diagResult.diagnosis_label).toLowerCase().includes("healthy") ? (
                        <CheckCircle2 size={15} className="text-[var(--status-healthy)]" />
                      ) : (
                        <ShieldAlert size={15} className="text-[var(--status-warning)]" />
                      )}
                      {diagResult.diagnosis_label}
                    </span>
                    <span className="mono text-[11.5px] text-[var(--text-muted)]">
                      {diagResult.confidence != null ? `${Math.round(diagResult.confidence * 100)}%` : t("field.advice")}
                    </span>
                  </div>
                  {diagResult.recommendations?.[0] && (
                    <div className="text-[12px] text-[var(--text-secondary)]">{diagResult.recommendations[0]}</div>
                  )}
                </div>
              ) : (
                <div className="text-[12px] text-[var(--text-muted)] pt-2 border-t border-[var(--border-hairline)]">{t("field.leafModel")} </div>
              )}
            </div>
          </div>

          {/* Pipe, Motor Pump & Far-Edge Water-Spread Physics + Motor Control */}
          <div className="v-card p-5 space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="font-semibold text-[16px] flex items-center gap-2">
                <Gauge size={18} className="text-[var(--accent)]" />{t("field.pump")} </div>
              {hydraulics && (
                <span className="mono text-[12px] px-2.5 py-1 rounded-lg bg-[var(--accent-soft)] text-[var(--accent)] font-semibold">{t("field.flow")} {hydraulics.recommended_throttle_pct}% · {hydraulics.effective_flow_lpm} {t("field.flowUnit")} </span>
              )}
            </div>

            <form onSubmit={saveHydraulics} className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 gap-2.5 items-end">
              <div>
                <label className="block text-[11.5px] text-[var(--text-muted)] mb-1">{t("field.method")}</label>
                <select
                  value={hydForm.irrigation_method}
                  onChange={(e) => setHydForm((s) => ({ ...s, irrigation_method: e.target.value }))}
                  className="v-input py-2 text-[13px]"
                >
                  <option value="drip">{t("field.drip")}</option>
                  <option value="sprinkler">{t("field.sprinkler")}</option>
                  <option value="furrow">{t("field.furrow")}</option>
                  <option value="flood">{t("field.flood")}</option>
                </select>
              </div>
              <div>
                <label className="block text-[11.5px] text-[var(--text-muted)] mb-1">{t("field.pipe")}</label>
                <input
                  type="number"
                  min="15"
                  max="200"
                  value={hydForm.pipe_diameter_mm}
                  onChange={(e) => setHydForm((s) => ({ ...s, pipe_diameter_mm: e.target.value }))}
                  className="v-input py-2 text-[13px]"
                />
              </div>
              <div>
                <label className="block text-[11.5px] text-[var(--text-muted)] mb-1">{t("field.edge")}</label>
                <input
                  type="number"
                  min="5"
                  max="2000"
                  value={hydForm.distance_from_motor_m}
                  onChange={(e) => setHydForm((s) => ({ ...s, distance_from_motor_m: e.target.value }))}
                  className="v-input py-2 text-[13px]"
                />
              </div>
              <div>
                <label className="block text-[11.5px] text-[var(--text-muted)] mb-1">{t("field.motor")}</label>
                <input
                  type="number"
                  step="0.5"
                  min="0.5"
                  max="25"
                  value={hydForm.motor_hp}
                  onChange={(e) => setHydForm((s) => ({ ...s, motor_hp: e.target.value }))}
                  className="v-input py-2 text-[13px]"
                />
              </div>
              <div>
                <label className="block text-[11.5px] text-[var(--text-muted)] mb-1">{t("field.layer")}</label>
                <input
                  type="number"
                  step="0.5"
                  min="0.5"
                  max="80"
                  value={hydForm.target_depth_mm}
                  onChange={(e) => setHydForm((s) => ({ ...s, target_depth_mm: e.target.value }))}
                  className="v-input py-2 text-[13px]"
                />
              </div>
              <button type="submit" className="v-btn-secondary py-2 justify-center text-[13px]">{t("field.calculate")} </button>
            </form>

            {hydraulics && (
              <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
                <div className="p-3 rounded-xl bg-[var(--bg-raised)] border border-[var(--border-hairline)]">
                  <div className="text-[11px] text-[var(--text-muted)]">{t("field.waterNeeded")}</div>
                  <div className="text-[17px] font-semibold mono mt-0.5">
                    {Math.round(hydraulics.gross_volume_litres).toLocaleString()} L
                  </div>
                </div>
                <div className="p-3 rounded-xl bg-[var(--bg-raised)] border border-[var(--border-hairline)]">
                  <div className="text-[11px] text-[var(--text-muted)]">{t("field.motorTime")}</div>
                  <div className="text-[17px] font-semibold mono mt-0.5">{hydraulics.runtime_minutes} min</div>
                </div>
                <div className="p-3 rounded-xl bg-[var(--bg-raised)] border border-[var(--border-hairline)]">
                  <div className="text-[11px] text-[var(--text-muted)]">{t("field.edgeReach")}</div>
                  <div className="text-[17px] font-semibold mono mt-0.5 text-[var(--accent)]">
                    {hydraulics.far_edge_delivery_pct}% ({hydraulics.friction_loss_m}m loss)
                  </div>
                </div>
                <div className="p-3 rounded-xl bg-[var(--bg-raised)] border border-[var(--border-hairline)]">
                  <div className="text-[11px] text-[var(--text-muted)]">{t("field.uniformity")}</div>
                  <div className="text-[17px] font-semibold mono mt-0.5">{hydraulics.distribution_uniformity_pct}%</div>
                </div>
              </div>
            )}

            <div className="flex flex-wrap items-center gap-2">
              <p className="text-[12.5px] text-[var(--text-muted)]">{t("field.controller")}</p>
              {motorStatusMsg && <span className="text-[12.5px] text-[var(--status-ok-text)]">{motorStatusMsg}</span>}
            </div>
          </div>

          {/* Growth Stage & Soil pH Row */}
          <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
            {gs?.auto_tracked && (
              <div className="v-card p-5 space-y-2.5">
                <div className="flex items-center justify-between">
                  <span className="font-semibold text-[15px] flex items-center gap-2">
                    <Sprout size={17} className="text-[var(--status-healthy)]" />{t("field.stage")} </span>
                  <span className="mono text-[12px] text-[var(--text-muted)]">{t("field.day")} {gs.days_since_sowing}/{gs.total_cycle_days}
                  </span>
                </div>
                <div className="text-[17px] font-semibold">{gs.current_stage}</div>
                <div className="h-2 rounded-full bg-[var(--bg-raised)] overflow-hidden">
                  <div
                    className="h-full bg-[var(--status-healthy)] rounded-full"
                    style={{ width: `${Math.min(100, gs.progress_pct)}%` }}
                  />
                </div>
                <div className="text-[12px] text-[var(--text-muted)]">{t("field.next")} {gs.next_stage} (~{gs.days_to_next_stage}d)
                </div>
              </div>
            )}

            <div className="v-card p-5 space-y-2.5">
              <div className="flex items-center justify-between">
                <span className="font-semibold text-[15px] flex items-center gap-2">
                  <FlaskConical size={17} className="text-[var(--accent)]" />{t("field.ph")} </span>
                {phInfo && (
                  <span className="mono text-[13px] font-semibold px-2 py-0.5 rounded bg-[var(--accent-soft)] text-[var(--accent)]">
                    pH {phInfo.ph}
                  </span>
                )}
              </div>
              {phInfo && <p className="text-[12.5px] text-[var(--text-secondary)]">{phInfo.advice}</p>}
              {phMsg && <div className="text-[12px] text-[var(--status-ok-text)]">{phMsg}</div>}
              <form onSubmit={saveSoilPh} className="flex items-center gap-2">
                <input
                  type="number"
                  step="0.1"
                  min="3.5"
                  max="9.5"
                  placeholder={t("field.updatePh")}
                  value={phInput}
                  onChange={(e) => setPhInput(e.target.value)}
                  className="v-input flex-1 py-1.5 text-[13px]"
                />
                <button type="submit" className="v-btn-primary py-1.5 px-3 text-[12.5px]">{t("field.savePh")} </button>
              </form>
            </div>
          </div>

          {/* Next-Best-Crop Recommendations */}
          {nextCrop?.recommendations?.length > 0 && (
            <div className="v-card p-5 space-y-3">
              <div className="font-semibold text-[15px] flex items-center gap-2">
                <TrendingUp size={17} className="text-[var(--accent)]" />{t("field.nextCrops")} </div>
              <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
                {nextCrop.recommendations.map((r: any) => (
                  <div key={r.crop} className="p-3.5 rounded-xl bg-[var(--bg-raised)] border border-[var(--border-hairline)] space-y-1">
                    <div className="flex justify-between items-center">
                      <span className="font-semibold text-[15px]">{r.crop}</span>
                      <span className="mono text-[12px] font-semibold text-[var(--accent)]">{r.match_score}%</span>
                    </div>
                    <div className="text-[12.5px] text-[var(--text-muted)]">{r.water_need} {t("field.demand")}</div>
                    <div className="text-[12px] text-[var(--text-secondary)]">{r.agronomic_benefit}</div>
                  </div>
                ))}
              </div>
            </div>
          )}

          {/* Field Alert Threshold Configuration */}
          <FieldAlertConfigCard fieldId={id} />

          <CropCycleCard key={id} fieldId={String(id)} defaultCrop={field.crop_type} onChange={loadAll} />

          {/* Manual Irrigation Log */}
          <form onSubmit={logIrrigation} className="v-card p-5 space-y-2.5">
            <div className="font-semibold text-[15px]">{t("field.manualLog")}</div>
            {irrMsg && <div className="text-[12.5px] text-[var(--status-ok-text)]">{irrMsg}</div>}
            <div className="flex flex-col sm:flex-row gap-2">
              <input
                className="v-input sm:max-w-xs py-2 text-[13px]"
                type="number"
                min="0"
                step="1"
                placeholder={t("field.litresApplied")}
                value={irrLitres}
                onChange={(e) => setIrrLitres(e.target.value)}
              />
              <button type="submit" className="v-btn-secondary py-2 px-4 text-[13px]">{t("field.logWater")} </button>
            </div>
          </form>
          <ConfirmDialog
            open={deleteOpen}
            title={`Delete ${field.field_name}?`}
            description={t("field.deletion")}
            confirmLabel="Delete Field"
            destructive
            loading={deleting}
            onConfirm={handleDelete}
            onCancel={() => setDeleteOpen(false)}
          />
        </div>
      )}
    </AppShell>
  )
}
