"use client"

import React, { useCallback, useEffect, useState } from "react"
import Link from "next/link"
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
  const [lang, setLang] = useState<"en" | "hi" | "kn">("en")
  const [alerts, setAlerts] = useState<any[]>([])
  const [fields, setFields] = useState<any[]>([])
  const [selectedField, setSelectedField] = useState("")
  const [selectedSev, setSelectedSev] = useState("")
  const [selectedDate, setSelectedDate] = useState("")
  const [detail, setDetail] = useState<any>(null)
  const [loading, setLoading] = useState(true)

  const t = COPY[lang]

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const qs = new URLSearchParams()
      if (selectedField) qs.set("field_id", selectedField)
      if (selectedSev) qs.set("severity", selectedSev)
      if (selectedDate) qs.set("from_date", `${selectedDate}T00:00:00Z`)
      const [a, f] = await Promise.all([
        api.get<any[]>(`/api/v1/alerts?${qs.toString()}`).catch(() => []),
        api.get<any[]>("/api/v1/fields/").catch(() => []),
      ])
      setAlerts(Array.isArray(a) ? a : [])
      setFields(Array.isArray(f) ? f : [])
    } finally {
      setLoading(false)
    }
  }, [selectedField, selectedSev, selectedDate])

  useEffect(() => {
    load()
  }, [load])

  async function openDetail(id: string) {
    const d = await api.get(`/api/v1/alerts/${id}`).catch(() => null)
    setDetail(d)
  }

  async function handleAck(id: string) {
    await api.post(`/api/v1/alerts/${id}/acknowledge`, {})
    load()
    if (detail?.id === id) openDetail(id)
  }

  async function handleResolve(id: string) {
    await api.post(`/api/v1/alerts/${id}/resolve`, {})
    load()
    if (detail?.id === id) openDetail(id)
  }

  const activeCount = alerts.filter((a) => a.status === "active").length

  function sevBadge(sev: string) {
    if (sev === "critical") return "bg-[var(--status-danger-bg)] text-[var(--status-danger-text)]"
    if (sev === "urgent" || sev === "warning") return "bg-[var(--status-warn-bg)] text-[var(--status-warn-text)]"
    return "bg-[var(--status-info-soft)] text-[var(--status-info)]"
  }

  function sevIcon(sev: string) {
    if (sev === "critical") return <ShieldAlert size={16} className="text-[var(--status-critical)]" />
    if (sev === "urgent" || sev === "warning") return <AlertTriangle size={16} className="text-[var(--status-warning)]" />
    return <Info size={16} className="text-[var(--status-info)]" />
  }

  return (
    <AppShell>
      <div className="space-y-5">
        <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
          <div>
            <div className="flex items-center gap-2.5">
              <h1 className="font-editorial text-[26px] font-semibold">{t.title}</h1>
              <span className="mono text-[12px] font-semibold px-2.5 py-0.5 rounded-full bg-[var(--accent-soft)] text-[var(--accent)]">
                {activeCount} {t.unread}
              </span>
            </div>
            <p className="text-[13.5px] text-[var(--text-secondary)]">{t.subtitle}</p>
          </div>
          <div className="flex items-center gap-2">
            <select
              value={lang}
              onChange={(e) => setLang(e.target.value as any)}
              className="v-input w-auto py-1.5 text-[12.5px]"
              aria-label="Language"
            >
              <option value="en">English</option>
              <option value="hi">हिन्दी</option>
              <option value="kn">ಕನ್ನಡ</option>
            </select>
            <button type="button" onClick={load} className="v-btn-secondary py-1.5 px-3 text-[13px]">
              <RefreshCw size={14} />
            </button>
          </div>
        </div>

        {/* Filters */}
        <div className="v-card p-3.5 grid grid-cols-1 sm:grid-cols-3 gap-2.5">
          <select value={selectedField} onChange={(e) => setSelectedField(e.target.value)} className="v-input py-2 text-[13px]">
            <option value="">{t.allFields}</option>
            {fields.map((f) => (
              <option key={f.id} value={f.id}>
                {f.field_name}
              </option>
            ))}
          </select>
          <select value={selectedSev} onChange={(e) => setSelectedSev(e.target.value)} className="v-input py-2 text-[13px]">
            <option value="">{t.allSeverities}</option>
            <option value="critical">Critical</option>
            <option value="urgent">Urgent</option>
            <option value="warning">Warning</option>
            <option value="info">Info</option>
          </select>
          <input
            type="date"
            value={selectedDate}
            onChange={(e) => setSelectedDate(e.target.value)}
            className="v-input py-2 text-[13px]"
          />
        </div>

        {/* Alert List + Detail */}
        <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
          <div className="lg:col-span-2 space-y-3">
            {loading ? (
              <div className="v-card p-6 text-[13.5px]">Loading alerts...</div>
            ) : alerts.length === 0 ? (
              <div className="v-card p-8 text-center space-y-2">
                <Bell size={24} className="mx-auto text-[var(--text-muted)]" />
                <div className="text-[14px] text-[var(--text-secondary)]">{t.empty}</div>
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
                        {a.severity}
                      </span>
                      <span className="text-[11px] mono px-2 py-0.5 rounded bg-[var(--bg-raised)] capitalize">
                        {a.status}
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
                        <button type="button" onClick={() => handleAck(a.id)} className="v-btn-primary py-1 px-2.5 text-[12px]">
                          {t.ack}
                        </button>
                      )}
                      {a.status !== "resolved" && (
                        <button type="button" onClick={() => handleResolve(a.id)} className="v-btn-secondary py-1 px-2.5 text-[12px]">
                          {t.resolve}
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
                <div className="text-[12px] mono space-y-1 p-3 rounded-xl bg-[var(--bg-raised)]">
                  <div>Source: {detail.source} {detail.model_version && `(${detail.model_version})`}</div>
                  {detail.prediction_horizon && <div>Horizon: +{detail.prediction_horizon}h</div>}
                  <div>Observed: {detail.observed_value ?? "—"} {detail.unit}</div>
                  <div>Threshold: {detail.threshold_value ?? "—"} {detail.unit}</div>
                  <div>Created: {detail.created_at ? new Date(detail.created_at).toLocaleString() : "—"}</div>
                </div>

                {detail.notification_jobs?.length > 0 && (
                  <div className="space-y-1.5">
                    <div className="text-[12.5px] font-semibold">Delivery Channels</div>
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
                  <span>Open Field & Thresholds</span>
                  <ArrowRight size={14} />
                </Link>
              </>
            ) : (
              <div className="text-[13px] text-[var(--text-muted)] flex items-center gap-2">
                <CheckCircle2 size={16} />
                <span>Select an alert to view evidence & delivery status.</span>
              </div>
            )}
          </div>
        </div>
      </div>
    </AppShell>
  )
}
