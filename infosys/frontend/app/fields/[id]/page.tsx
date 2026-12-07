"use client"

import React, { useCallback, useEffect, useState } from "react"
import Link from "next/link"
import { useParams, useRouter } from "next/navigation"
import { AppShell } from "@/components/AppShell"
import { MoistureRangeBar } from "@/components/MoistureRangeBar"
import { RainMoistureChart, HistoryReadingPoint, HistoryWeatherPoint } from "@/components/RainMoistureChart"
import { FieldAlertConfigCard } from "@/components/FieldAlertConfigCard"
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
  const params = useParams()
  const router = useRouter()
  const id = String(params?.id || "")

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

  async function sendMotorCmd(command: "START" | "AUTO_THROTTLE" | "STOP") {
    const throttle = command === "AUTO_THROTTLE" ? hydraulics?.recommended_throttle_pct ?? 85 : 100
    const runtime = command === "STOP" ? 0 : hydraulics?.runtime_minutes ?? 30
    const res = await api.post<any>(`/api/v1/fields/${id}/motor-command`, {
      command,
      throttle_pct: throttle,
      runtime_minutes: runtime,
      target_depth_mm: Number(hydForm.target_depth_mm) || 4,
    })
    setMotorStatusMsg(
      command === "STOP"
        ? "Motor stopped."
        : `Motor ${command} (${res.throttle_pct}%) · ${res.effective_flow_lpm} L/min for ${res.runtime_minutes} min (~${Math.round(res.estimated_litres).toLocaleString()} L).`
    )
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
    await api.del(`/api/v1/fields/${id}`)
    router.push("/fields")
  }

  const gs = nextCrop?.growth_stage
  const phInfo = nextCrop?.soil_ph

  return (
    <AppShell>
      {loading ? (
        <div className="v-card p-6 text-[13.5px]">Loading field...</div>
      ) : !field ? (
        <div className="v-card p-6 text-[13.5px]">Field not found.</div>
      ) : (
        <div className="space-y-5">
          {/* Header */}
          <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
            <div>
              <h1 className="font-editorial text-[26px] font-semibold">{field.field_name}</h1>
              <p className="text-[13.5px] text-[var(--text-secondary)]">
                {field.crop_type} · {field.soil_type} · {gs?.current_stage || field.growth_stage} · {field.area_acres} acres
              </p>
            </div>
            <div className="flex items-center gap-2">
              <Link href={`/fields/${id}/edit`} className="v-btn-secondary py-2 px-3 text-[13px]">
                Edit Field
              </Link>
              <button
                type="button"
                onClick={handleDelete}
                className="px-3 py-2 rounded-lg border border-[var(--status-danger-text)]/40 text-[var(--status-danger-text)] text-[13px] font-medium"
              >
                Delete
              </button>
            </div>
          </div>

          {/* 5-Day (120h) Moisture & Bright Rain Chart */}
          {history && (history.readings.length > 0 || history.weather.length > 0) && (
            <div className="v-card p-5 space-y-2">
              <h2 className="text-[16px] font-semibold">5-Day Moisture & Rainfall (120h)</h2>
              <RainMoistureChart
                readings={history.readings}
                weather={history.weather}
                thresholdLow={guidance?.threshold_low ?? 28}
                thresholdHigh={guidance?.threshold_high ?? 46}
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
                    <Droplets size={17} className="text-[var(--accent)]" />
                    Water & ML Optimizer
                  </span>
                  <button type="button" onClick={runMlSchedule} className="v-btn-primary py-1.5 px-3 text-[12px]">
                    Optimize
                  </button>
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
                      {mlSchedule.action} · {Math.round(mlSchedule.recommended_litres || 0).toLocaleString()} L (
                      {mlSchedule.recommended_irrigation_mm} mm)
                    </div>
                    <div className="text-[12px] text-[var(--text-secondary)]">
                      Window: {mlSchedule.recommended_window} ({mlSchedule.model_name})
                    </div>
                  </div>
                )}
              </div>

              {prediction && (
                <div className="pt-2 border-t border-[var(--border-hairline)] text-[13px] flex items-center justify-between">
                  <span className="text-[var(--text-muted)]">24h ML Forecast</span>
                  <span className="mono font-semibold">
                    {prediction.current_moisture}% → {prediction.predicted_moisture}%
                  </span>
                </div>
              )}
            </div>

            {/* Square 2: Plant Disease ML Detection */}
            <div className="v-card p-5 flex flex-col justify-between space-y-3">
              <div className="space-y-3">
                <div className="font-semibold text-[15px] flex items-center gap-2">
                  <ImagePlus size={17} className="text-[var(--accent)]" />
                  Leaf Disease Scan
                </div>

                <div className="flex flex-col gap-2.5">
                  <label className="v-btn-primary cursor-pointer justify-center py-2.5">
                    <ImagePlus size={15} />
                    <span>{uploadingPhoto ? "Scanning..." : "Upload Leaf Photo"}</span>
                    <input type="file" accept="image/*" onChange={handleLeafPhotoUpload} className="hidden" />
                  </label>
                  <form onSubmit={runVisionDiagnose} className="flex gap-2">
                    <input
                      className="v-input flex-1 py-2 text-[13px]"
                      placeholder="Or type spots / yellow leaves..."
                      value={symptoms}
                      onChange={(e) => setSymptoms(e.target.value)}
                    />
                    <button type="submit" className="v-btn-secondary py-2 px-3 text-[12.5px]">
                      Check
                    </button>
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
                      {Math.round((diagResult.confidence || 0) * 100)}%
                    </span>
                  </div>
                  {diagResult.recommendations?.[0] && (
                    <div className="text-[12px] text-[var(--text-secondary)]">{diagResult.recommendations[0]}</div>
                  )}
                </div>
              ) : (
                <div className="text-[12px] text-[var(--text-muted)] pt-2 border-t border-[var(--border-hairline)]">
                  Uses trained 22-class EfficientNet-B0 pathology model.
                </div>
              )}
            </div>
          </div>

          {/* Pipe, Motor Pump & Far-Edge Water-Spread Physics + Motor Control */}
          <div className="v-card p-5 space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="font-semibold text-[16px] flex items-center gap-2">
                <Gauge size={18} className="text-[var(--accent)]" />
                Pipe, Pump & Far-Edge Water Control
              </div>
              {hydraulics && (
                <span className="mono text-[12px] px-2.5 py-1 rounded-lg bg-[var(--accent-soft)] text-[var(--accent)] font-semibold">
                  Throttle {hydraulics.recommended_throttle_pct}% · {hydraulics.effective_flow_lpm} L/min
                </span>
              )}
            </div>

            <form onSubmit={saveHydraulics} className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 gap-2.5 items-end">
              <div>
                <label className="block text-[11.5px] text-[var(--text-muted)] mb-1">Method</label>
                <select
                  value={hydForm.irrigation_method}
                  onChange={(e) => setHydForm((s) => ({ ...s, irrigation_method: e.target.value }))}
                  className="v-input py-2 text-[13px]"
                >
                  <option value="drip">Drip</option>
                  <option value="sprinkler">Sprinkler</option>
                  <option value="furrow">Furrow</option>
                  <option value="flood">Flood</option>
                </select>
              </div>
              <div>
                <label className="block text-[11.5px] text-[var(--text-muted)] mb-1">Pipe Size (mm)</label>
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
                <label className="block text-[11.5px] text-[var(--text-muted)] mb-1">Far Edge (m)</label>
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
                <label className="block text-[11.5px] text-[var(--text-muted)] mb-1">Motor (HP)</label>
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
                <label className="block text-[11.5px] text-[var(--text-muted)] mb-1">Min Layer (mm)</label>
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
              <button type="submit" className="v-btn-secondary py-2 justify-center text-[13px]">
                Calculate
              </button>
            </form>

            {hydraulics && (
              <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
                <div className="p-3 rounded-xl bg-[var(--bg-raised)] border border-[var(--border-hairline)]">
                  <div className="text-[11px] text-[var(--text-muted)]">Water Needed (Gross)</div>
                  <div className="text-[17px] font-semibold mono mt-0.5">
                    {Math.round(hydraulics.gross_volume_litres).toLocaleString()} L
                  </div>
                </div>
                <div className="p-3 rounded-xl bg-[var(--bg-raised)] border border-[var(--border-hairline)]">
                  <div className="text-[11px] text-[var(--text-muted)]">Motor Runtime</div>
                  <div className="text-[17px] font-semibold mono mt-0.5">{hydraulics.runtime_minutes} min</div>
                </div>
                <div className="p-3 rounded-xl bg-[var(--bg-raised)] border border-[var(--border-hairline)]">
                  <div className="text-[11px] text-[var(--text-muted)]">Far-Edge Reach</div>
                  <div className="text-[17px] font-semibold mono mt-0.5 text-[var(--accent)]">
                    {hydraulics.far_edge_delivery_pct}% ({hydraulics.friction_loss_m}m loss)
                  </div>
                </div>
                <div className="p-3 rounded-xl bg-[var(--bg-raised)] border border-[var(--border-hairline)]">
                  <div className="text-[11px] text-[var(--text-muted)]">Uniformity</div>
                  <div className="text-[17px] font-semibold mono mt-0.5">{hydraulics.distribution_uniformity_pct}%</div>
                </div>
              </div>
            )}

            <div className="flex flex-wrap items-center gap-2">
              <button type="button" onClick={() => sendMotorCmd("AUTO_THROTTLE")} className="v-btn-primary text-[12.5px] py-2 px-3.5">
                <Play size={14} />
                <span>Auto-Run Motor ({hydraulics?.recommended_throttle_pct ?? 85}%)</span>
              </button>
              <button type="button" onClick={() => sendMotorCmd("START")} className="v-btn-secondary text-[12.5px] py-2 px-3">
                Start 100%
              </button>
              <button type="button" onClick={() => sendMotorCmd("STOP")} className="v-btn-ghost text-[12.5px] py-2 px-3 text-[var(--status-critical)]">
                <Square size={13} />
                <span>Stop</span>
              </button>
              {motorStatusMsg && <span className="text-[12.5px] text-[var(--status-ok-text)]">{motorStatusMsg}</span>}
            </div>
          </div>

          {/* Growth Stage & Soil pH Row */}
          <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
            {gs && (
              <div className="v-card p-5 space-y-2.5">
                <div className="flex items-center justify-between">
                  <span className="font-semibold text-[15px] flex items-center gap-2">
                    <Sprout size={17} className="text-[var(--status-healthy)]" />
                    Growth Stage
                  </span>
                  <span className="mono text-[12px] text-[var(--text-muted)]">
                    Day {gs.days_since_sowing}/{gs.total_cycle_days}
                  </span>
                </div>
                <div className="text-[17px] font-semibold">{gs.current_stage}</div>
                <div className="h-2 rounded-full bg-[var(--bg-raised)] overflow-hidden">
                  <div
                    className="h-full bg-[var(--status-healthy)] rounded-full"
                    style={{ width: `${Math.min(100, gs.progress_pct)}%` }}
                  />
                </div>
                <div className="text-[12px] text-[var(--text-muted)]">
                  Next: {gs.next_stage} (~{gs.days_to_next_stage}d)
                </div>
              </div>
            )}

            <div className="v-card p-5 space-y-2.5">
              <div className="flex items-center justify-between">
                <span className="font-semibold text-[15px] flex items-center gap-2">
                  <FlaskConical size={17} className="text-[var(--accent)]" />
                  Soil pH
                </span>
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
                  placeholder="Update pH (e.g. 6.4)"
                  value={phInput}
                  onChange={(e) => setPhInput(e.target.value)}
                  className="v-input flex-1 py-1.5 text-[13px]"
                />
                <button type="submit" className="v-btn-primary py-1.5 px-3 text-[12.5px]">
                  Save
                </button>
              </form>
            </div>
          </div>

          {/* Next-Best-Crop Recommendations */}
          {nextCrop?.recommendations?.length > 0 && (
            <div className="v-card p-5 space-y-3">
              <div className="font-semibold text-[15px] flex items-center gap-2">
                <TrendingUp size={17} className="text-[var(--accent)]" />
                Next Best Crops
              </div>
              <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
                {nextCrop.recommendations.map((r: any) => (
                  <div key={r.crop} className="p-3.5 rounded-xl bg-[var(--bg-raised)] border border-[var(--border-hairline)] space-y-1">
                    <div className="flex justify-between items-center">
                      <span className="font-semibold text-[15px]">{r.crop}</span>
                      <span className="mono text-[12px] font-semibold text-[var(--accent)]">{r.match_score}%</span>
                    </div>
                    <div className="text-[12.5px] mono text-[var(--status-healthy)]">
                      ₹{Number(r.estimated_profit_inr_acre).toLocaleString()}/ac · {r.expected_yield_t_acre} t/ac
                    </div>
                    <div className="text-[12px] text-[var(--text-secondary)]">{r.agronomic_benefit}</div>
                  </div>
                ))}
              </div>
            </div>
          )}

          {/* Field Alert Threshold Configuration */}
          <FieldAlertConfigCard fieldId={id} />

          {/* Manual Irrigation Log */}
          <form onSubmit={logIrrigation} className="v-card p-5 space-y-2.5">
            <div className="font-semibold text-[15px]">Manual Water Log</div>
            {irrMsg && <div className="text-[12.5px] text-[var(--status-ok-text)]">{irrMsg}</div>}
            <div className="flex flex-col sm:flex-row gap-2">
              <input
                className="v-input sm:max-w-xs py-2 text-[13px]"
                type="number"
                min="0"
                step="1"
                placeholder="Litres applied"
                value={irrLitres}
                onChange={(e) => setIrrLitres(e.target.value)}
              />
              <button type="submit" className="v-btn-secondary py-2 px-4 text-[13px]">
                Log Water
              </button>
            </div>
          </form>
        </div>
      )}
    </AppShell>
  )
}
