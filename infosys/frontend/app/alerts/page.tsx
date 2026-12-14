"use client"

import React, { useCallback, useEffect, useState } from "react"
import Link from "next/link"
import { SpeakButton } from "@/components/SpeakButton"
import { Lang, useI18n } from "@/lib/i18n"
import { AppShell } from "@/components/AppShell"
import { api } from "@/lib/api"
import {
  Bell,
  CheckCircle2,
  AlertTriangle,
  ShieldAlert,
  Info,
  RefreshCw,
  ArrowRight,
} from "lucide-react"

const COPY = {
  en: {
    title: "Alert Centre",
    subtitle: "Active field alerts, ML forecasts, and delivery history",
    unread: "Active alerts",
    ack: "Acknowledge",
    resolve: "Resolve",
    allFields: "All fields",
    allSeverities: "All severities",
    empty: "No alerts match your filters.",
  },
  hi: {
    title: "अलर्ट केंद्र",
    subtitle: "सक्रिय खेत अलर्ट, ML पूर्वानुमान और डिलीवरी स्थिति",
    unread: "सक्रिय अलर्ट",
    ack: "स्वीकार करें",
    resolve: "समाधान करें",
    allFields: "सभी खेत",
    allSeverities: "सभी स्तर",
    empty: "कोई अलर्ट नहीं मिला।",
  },
  kn: {
    title: "ಎಚ್ಚರಿಕೆ ಕೇಂದ್ರ",
    subtitle: "ಸಕ್ರಿಯ ಹೊಲದ ಎಚ್ಚರಿಕೆಗಳು ಮತ್ತು ML ಮುನ್ಸೂಚನೆ",
    unread: "ಸಕ್ರಿಯ ಎಚ್ಚರಿಕೆಗಳು",
    ack: "ಒಪ್ಪಿಕೊಳ್ಳಿ",
    resolve: "ಪರಿಹರಿಸಿ",
    allFields: "ಎಲ್ಲಾ ಹೊಲಗಳು",
    allSeverities: "ಎಲ್ಲಾ ಮಟ್ಟಗಳು",
    empty: "ಯಾವುದೇ ಎಚ್ಚರಿಕೆಗಳಿಲ್ಲ.",
  },
}

export default function AlertsPage() {
  const { lang, setLang, t } = useI18n()
  const [alerts, setAlerts] = useState<any[]>([])
  const [fields, setFields] = useState<any[]>([])
  const [selectedField, setSelectedField] = useState("")
  const [selectedSev, setSelectedSev] = useState("")
  const [selectedCategory, setSelectedCategory] = useState("")
  const [selectedStatus, setSelectedStatus] = useState("")
  const [selectedDate, setSelectedDate] = useState("")
  const [detail, setDetail] = useState<any>(null)
  const [loadError, setLoadError] = useState(false)
  const [actionError, setActionError] = useState("")
  const [loading, setLoading] = useState(true)
  const [evaluatingFarm, setEvaluatingFarm] = useState(false)

  const copy = COPY[lang]

  const load = useCallback(async () => {
    setLoading(true)
    setLoadError(false)
    try {
      const qs = new URLSearchParams()
      if (selectedField) qs.set("field_id", selectedField)
      if (selectedSev) qs.set("severity", selectedSev)
      if (selectedCategory) qs.set("category", selectedCategory)
      if (selectedStatus) qs.set("status", selectedStatus)
      if (selectedDate) qs.set("from_date", `${selectedDate}T00:00:00Z`)
      const [a, f] = await Promise.all([
        api.get<any[]>(`/api/v1/alerts?${qs.toString()}`),
        api.get<any[]>("/api/v1/fields/").catch(() => []),
      ])
      setAlerts(Array.isArray(a) ? a : [])
      setFields(Array.isArray(f) ? f : [])
    } catch {
      setLoadError(true)
    } finally {
      setLoading(false)
    }
  }, [selectedField, selectedSev, selectedCategory, selectedStatus, selectedDate])

  async function handleEvaluateFarm() {
    setEvaluatingFarm(true)
    setActionError("")
    try {
      await api.post("/api/v1/alerts/evaluate-farm", {})
      await load()
    } catch {
      setActionError("alerts.evaluateError")
    } finally {
      setEvaluatingFarm(false)
    }
  }

  useEffect(() => {
    load()
  }, [load])

  const openDetail = useCallback(async (id: string) => {
    setActionError("")
    try {
      setDetail(await api.get(`/api/v1/alerts/${encodeURIComponent(id)}`))
    } catch {
      setDetail(null)
      setActionError("alerts.detailError")
    }
  }, [])

  useEffect(() => {
    const id = new URLSearchParams(window.location.search).get("id")
    if (id) void openDetail(id)
  }, [openDetail])

  async function updateAlert(id: string, action: "acknowledge" | "resolve") {
    setActionError("")
    try {
      await api.post(`/api/v1/alerts/${id}/${action}`, {})
      await load()
      if (detail?.id === id) await openDetail(id)
    } catch {
      setActionError("alerts.updateError")
    }
  }

  const activeCount = alerts.filter((a) => a.status === "active").length

  function sevBadge(sev: string) {
    if (sev === "critical") return "bg-[var(--status-danger-bg)] text-[var(--status-danger-text)]"
    if (sev === "high" || sev === "urgent" || sev === "warning") return "bg-[var(--status-warn-bg)] text-[var(--status-warn-text)]"
    return "bg-[var(--status-info-soft)] text-[var(--status-info)]"
  }

  function sevIcon(sev: string) {
    if (sev === "critical") return <ShieldAlert size={16} className="text-[var(--status-critical)]" />
    if (sev === "high" || sev === "urgent" || sev === "warning") return <AlertTriangle size={16} className="text-[var(--status-warning)]" />
    return <Info size={16} className="text-[var(--status-info)]" />
  }

  return (
    <AppShell>
      <div className="space-y-5">
        <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
          <div>
            <div className="flex items-center gap-2.5">
              <h1 className="font-editorial text-[26px] font-semibold">{copy.title}</h1>
              <span className="mono text-[12px] font-semibold px-2.5 py-0.5 rounded-full bg-[var(--accent-soft)] text-[var(--accent)]">
                {activeCount} {copy.unread}
              </span>
            </div>
            <p className="text-[13.5px] text-[var(--text-secondary)]">{copy.subtitle}</p>
          </div>
          <div className="flex items-center gap-2">
            <select
              value={lang}
              onChange={(e) => setLang(e.target.value as Lang)}
              className="v-input w-auto py-1.5 text-[12.5px]"
              aria-label={t("common.language")}
            >
              <option value="en">English</option>
              <option value="hi">हिन्दी</option>
              <option value="kn">ಕನ್ನಡ</option>
            </select>
            <button type="button" onClick={handleEvaluateFarm} disabled={evaluatingFarm} className="v-btn-primary py-1.5 px-3 text-[13px]">
              {evaluatingFarm ? t("alerts.evaluating") : t("alerts.evaluate")}
            </button>
            <button type="button" onClick={load} className="v-btn-secondary py-1.5 px-3 text-[13px]">
              <RefreshCw size={14} />
            </button>
          </div>
        </div>

        {/* Filters */}
        <div className="v-card p-3.5 grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-2.5">
          <select value={selectedField} onChange={(e) => setSelectedField(e.target.value)} className="v-input py-2 text-[13px]">
            <option value="">{copy.allFields}</option>
            {fields.map((f) => (
              <option key={f.id} value={f.id}>
                {f.field_name}
              </option>
            ))}
          </select>
          <select value={selectedCategory} onChange={(e) => setSelectedCategory(e.target.value)} className="v-input py-2 text-[13px]">
            <option value="">{t("alerts.categories")}</option>
            <option value="drought_risk">{t("alerts.drought")}</option>
            <option value="over_watering">{t("alerts.overwater")}</option>
            <option value="sensor_failure">{t("alerts.sensor")}</option>
            <option value="soil_health">{t("alerts.soil")}</option>
          </select>
          <select value={selectedSev} onChange={(e) => setSelectedSev(e.target.value)} className="v-input py-2 text-[13px]">
            <option value="">{copy.allSeverities}</option>
            <option value="critical">{t("common.critical")}</option>
            <option value="high">{t("common.high")}</option>
            <option value="warning">{t("common.warning")}</option>
            <option value="info">{t("common.info")}</option>
          </select>
          <select value={selectedStatus} onChange={(e) => setSelectedStatus(e.target.value)} className="v-input py-2 text-[13px]">
            <option value="">{t("alerts.statuses")}</option>
            <option value="active">{t("common.active")}</option>
            <option value="acknowledged">{t("common.acknowledged")}</option>
            <option value="resolved">{t("common.resolved")}</option>
            <option value="suppressed">{t("common.suppressed")}</option>
          </select>
          <input
            type="date"
            value={selectedDate}
            onChange={(e) => setSelectedDate(e.target.value)}
            className="v-input py-2 text-[13px]"
          />
        </div>

        {actionError && <p role="alert">{t(actionError)}</p>}

        {/* Alert List + Detail */}
        <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
          <div className="lg:col-span-2 space-y-3">
            {loading ? (
              <div className="v-card p-6 text-[13.5px]">{t("alerts.loading")}</div>
            ) : loadError ? (
              <p className="v-card p-5" role="alert">{t("alerts.loadError")}</p>
            ) : alerts.length === 0 ? (
              <div className="v-card p-8 text-center space-y-2">
                <Bell size={24} className="mx-auto text-[var(--text-muted)]" />
                <div className="text-[14px] text-[var(--text-secondary)]">{copy.empty}</div>
              </div>
            ) : (
              alerts.map((a) => (
                <div
                  key={a.id}
                  onClick={() => openDetail(a.id)}
                  className="v-card p-4 space-y-2.5 cursor-pointer hover:border-[var(--accent)]"
                >
                  <div className="flex flex-wrap items-start justify-between gap-2">
                    <div className="flex items-center gap-2 min-w-0">
                      {sevIcon(a.severity)}
                      <span className="font-semibold text-[15px] truncate">{a.title}</span>
                    </div>
                    <div className="flex items-center gap-1.5 shrink-0">
                      <span className={`text-[11px] font-semibold px-2 py-0.5 rounded capitalize ${sevBadge(a.severity)}`}>
                        {t(`common.${a.severity}`, a.severity)}
                      </span>
                      <span className="text-[11px] mono px-2 py-0.5 rounded bg-[var(--bg-raised)] capitalize">
                        {t(`common.${a.status}`, a.status)}
                      </span>
                    </div>
                  </div>

                  <p className="text-[13px] text-[var(--text-secondary)]">{a.description}</p>

                  <div className="flex flex-wrap items-center justify-between gap-2 pt-1 text-[12px]">
                    <div className="mono text-[var(--text-muted)]">
                      {a.field_name || `Field #${a.field_id}`} · {a.source}
                      {a.observed_value != null ? ` · Obs: ${a.observed_value}${a.unit}` : ""}
                      {a.confidence != null ? ` · ${Math.round(a.confidence * 100)}% conf` : ""}
                    </div>
                    <div className="flex items-center gap-2" onClick={(e) => e.stopPropagation()}>
                      {a.status === "active" && (
                        <button type="button" onClick={() => updateAlert(a.id, "acknowledge")} className="v-btn-primary py-1 px-2.5 text-[12px]">
                          {copy.ack}
                        </button>
                      )}
                      {a.status !== "resolved" && (
                        <button type="button" onClick={() => updateAlert(a.id, "resolve")} className="v-btn-secondary py-1 px-2.5 text-[12px]">
                          {copy.resolve}
                        </button>
                      )}
                    </div>
                  </div>
                </div>
              ))
            )}
          </div>

          {/* Detail Panel */}
          <div className="v-card p-5 space-y-3 h-fit">
            {detail ? (
              <>
                <div className="font-semibold text-[15px]">{detail.title}</div>
                <p className="text-[13px] text-[var(--text-secondary)]">{detail.description}</p>
                <SpeakButton key={`${detail.id}-${lang}`} source={{ kind: "alert", id: detail.id }} />
                {detail.recommended_action && (
                  <div className="text-[12.5px] p-2.5 rounded-lg bg-[var(--accent-soft)] text-[var(--accent)]">
                    <strong>{t("alerts.action")}</strong> {detail.recommended_action}
                  </div>
                )}
                {detail.suppression_reason && (
                  <div className="text-[12.5px] p-2.5 rounded-lg bg-[var(--status-warn-bg)] text-[var(--status-warn-text)]">
                    <strong>{t("alerts.suppressed")}</strong> {detail.suppression_reason}
                  </div>
                )}
                <div className="text-[12px] mono space-y-1 p-3 rounded-xl bg-[var(--bg-raised)]">
                  <div>{t("alerts.category")} {detail.alert_category || detail.alert_type}</div>
                  <div>{t("alerts.source")} {detail.source} {detail.model_name ? `(${detail.model_name} ${detail.model_version || ""})` : detail.model_version && `(${detail.model_version})`}</div>
                  {detail.prediction_horizon && <div>{t("alerts.horizon")}{detail.prediction_horizon}h</div>}
                  <div>{t("alerts.observed")} {detail.observed_value ?? "—"} {detail.unit}</div>
                  <div>{t("alerts.threshold")} {detail.threshold_value ?? "—"} {detail.unit}</div>
                  <div>{t("alerts.created")} {detail.created_at ? new Date(detail.created_at).toLocaleString(`${lang}-IN`) : "—"}</div>
                  {detail.last_evaluated_at && <div>{t("alerts.checked")} {new Date(detail.last_evaluated_at).toLocaleString(`${lang}-IN`)}</div>}
                </div>

                {detail.notification_jobs?.length > 0 && (
                  <div className="space-y-1.5">
                    <div className="text-[12.5px] font-semibold">{t("alerts.delivery")}</div>
                    {detail.notification_jobs.map((j: any) => (
                      <div key={j.id} className="flex items-center justify-between text-[12px] p-2 rounded-lg bg-[var(--bg-raised)]">
                        <span className="uppercase font-semibold mono">{j.channel}</span>
                        <span className="mono">{j.status} ({j.attempt_count}x)</span>
                      </div>
                    ))}
                  </div>
                )}

                <Link
                  href={`/fields/${detail.field_id}`}
                  className="inline-flex items-center gap-1 text-[13px] font-semibold text-[var(--accent)] hover:underline"
                >
                  <span>{t("alerts.openField")}</span>
                  <ArrowRight size={14} />
                </Link>
              </>
            ) : (
              <div className="text-[13px] text-[var(--text-muted)] flex items-center gap-2">
                <CheckCircle2 size={16} />
                <span>{t("alerts.select")}</span>
              </div>
            )}
          </div>
        </div>
      </div>
    </AppShell>
  )
}
