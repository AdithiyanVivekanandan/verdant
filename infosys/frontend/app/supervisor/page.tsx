"use client"

import { useI18n } from "@/lib/i18n"
import React, { useCallback, useEffect, useState } from "react"
import Link from "next/link"
import { AppShell } from "@/components/AppShell"
import { PageHeader } from "@/components/ui/PageHeader"
import { MetricCard } from "@/components/ui/MetricCard"
import { StatusBadge } from "@/components/ui/StatusBadge"
import { CardSkeleton } from "@/components/ui/Skeleton"
import { ErrorState } from "@/components/ui/ErrorState"
import { EmptyState } from "@/components/ui/EmptyState"
import { api } from "@/lib/api"
import { ShieldCheck, Mail, RefreshCw } from "lucide-react"

export default function SupervisorPage() {
  const { t } = useI18n()
  const [summary, setSummary] = useState<any>(null)
  const [opsHealth, setOpsHealth] = useState<any>(null)
  const [error, setError] = useState("")
  const [report, setReport] = useState("")
  const [focusedAlert, setFocusedAlert] = useState<{ title: string; description: string; field_name: string } | null>(null)
  const [linkError, setLinkError] = useState("")
  const [downloading, setDownloading] = useState(false)
  const [loading, setLoading] = useState(true)

  const load = useCallback(async () => {
    setLoading(true)
    setError("")
    setLinkError("")
    const params = new URLSearchParams(window.location.search)
    const reportId = params.get("report")
    const alertId = params.get("alert")
    const fieldId = params.get("field")
    const scheduleId = params.get("schedule")
    const scope = new URLSearchParams()
    if (fieldId) scope.set("field_id", fieldId)
    if (scheduleId) scope.set("schedule_id", scheduleId)
    setReport(reportId || "")
    setFocusedAlert(null)
    try {
      const [s, h] = await Promise.all([
        api.get(`/api/v1/supervisor/notification-summary?${scope}`),
        api.get("/api/v1/ops/notification-health").catch(() => null),
      ])
      setSummary(s)
      setOpsHealth(h)
      if (scheduleId && !(s as { irrigation_plan?: unknown }).irrigation_plan) {
        setLinkError("This irrigation plan is unavailable for the selected field.")
      }
      if (alertId) {
        try {
          setFocusedAlert(await api.get(`/api/v1/alerts/${encodeURIComponent(alertId)}`))
        } catch {
          setLinkError("This alert is no longer available in your assigned fields.")
        }
      }
    } catch (e: any) {
      setError(e?.message || "Supervisor access required.")
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    load()
  }, [load])

  async function downloadWeeklyReport() {
    setDownloading(true)
    setLinkError("")
    try {
      const csv = await api.get<string>(`/api/v1/supervisor/weekly-reports/${encodeURIComponent(report)}`)
      const url = URL.createObjectURL(new Blob([csv], { type: "text/csv;charset=utf-8" }))
      const link = document.createElement("a")
      link.href = url
      link.download = "verdant-weekly-report.csv"
      link.click()
      setTimeout(() => URL.revokeObjectURL(url), 1000)
    } catch {
      setLinkError("The weekly report could not be downloaded. Make sure its fields are still assigned to you.")
    } finally {
      setDownloading(false)
    }
  }

  return (
    <AppShell>
      <div className="space-y-6">
        <PageHeader
          title={t("supervisor.title")}
          subtitle={t("supervisor.intro")}
          actions={
            <>
              <button type="button" onClick={load} className="v-btn-secondary min-h-[40px] py-2 px-3 text-[13px]">
                <RefreshCw size={14} className={loading ? "animate-spin" : ""} />
                <span>{t("supervisor.refresh")}</span>
              </button>
              <Link href="/settings" className="v-btn-secondary min-h-[40px] py-2 px-3 text-[13px]">
                <Mail size={14} />
                <span>{t("supervisor.emailPrefs")}</span>
              </Link>
            </>
          }
        />

        {report && !error && (
          <section className="v-card p-4 space-y-3" aria-label={t("supervisor.weekly")}>
            <h2 className="text-base font-semibold">{t("supervisor.weekly")}</h2>
            <button type="button" disabled={loading || downloading} onClick={downloadWeeklyReport} className="v-btn-primary min-h-[44px]">
              {downloading ? "Downloading…" : t("supervisor.csv")}
            </button>
          </section>
        )}
        {!loading && !error && summary?.irrigation_plan && (
          <section className="v-card p-4 space-y-3">
            <h2 className="text-base font-semibold">{t("supervisor.plan")} {summary.irrigation_plan.field_name}</h2>
            {summary.irrigation_plan.reason && <p className="text-sm">{summary.irrigation_plan.reason}</p>}
            <dl className="space-y-2 text-sm">
              {summary.irrigation_plan.facts.map(([label, value]: [string, string]) => (
                <div key={label} className="flex flex-wrap gap-x-2">
                  <dt className="font-medium">{label}</dt>
                  <dd>{value}</dd>
                </div>
              ))}
            </dl>
          </section>
        )}
        {focusedAlert && (
          <section className="v-card p-4 space-y-2" aria-label={t("supervisor.alert")}>
            <h2 className="font-semibold">{focusedAlert.title}</h2>
            <p className="text-sm text-[var(--text-secondary)]">{focusedAlert.description}</p>
          </section>
        )}
        {linkError && <p role="alert" className="text-sm">{linkError}</p>}

        {loading ? (
          <div className="space-y-4">
            <CardSkeleton lines={3} />
            <CardSkeleton lines={4} />
          </div>
        ) : error ? (
          <ErrorState title={t("supervisor.scope")} message={error} onRetry={load} />
        ) : (
          <>
            <div className="grid grid-cols-2 lg:grid-cols-4 gap-3 sm:gap-4">
              <MetricCard label={t("supervisor.farmers")} value={summary?.assigned_farmers ?? 0} />
              <MetricCard
                label={t("supervisor.critical")}
                value={summary?.critical_unresolved ?? 0}
                tone={(summary?.critical_unresolved ?? 0) > 0 ? "critical" : "default"}
              />
              <MetricCard
                label={t("supervisor.active")}
                value={summary?.active_unresolved ?? 0}
                tone={(summary?.active_unresolved ?? 0) > 0 ? "warn" : "default"}
              />
              <MetricCard
                label={t("supervisor.delivered")}
                value={`${summary?.delivery_summary?.delivered ?? 0} / ${summary?.delivery_summary?.total_jobs ?? 0}`}
                tone="healthy"
              />
            </div>

            {opsHealth && (
              <div className="v-card p-5 space-y-3">
                <div className="flex items-center gap-2 font-semibold text-[15px]">
                  <ShieldCheck size={17} className="text-[var(--accent)]" />
                  <span>{t("supervisor.health")}</span>
                </div>
                <div className="grid grid-cols-2 sm:grid-cols-4 gap-3 text-[13px] mono">
                  <div className="p-3 rounded-xl bg-[var(--bg-raised)]">{t("supervisor.queue")} {opsHealth.queue_depth}</div>
                  <div className="p-3 rounded-xl bg-[var(--bg-raised)]">{t("supervisor.retry")} {opsHealth.jobs_retrying}</div>
                  <div className="p-3 rounded-xl bg-[var(--bg-raised)]">{t("supervisor.dead")} {opsHealth.dead_letter_count}</div>
                  <div className="p-3 rounded-xl bg-[var(--bg-raised)]">{t("supervisor.latency")} {opsHealth.avg_delivery_latency_seconds}s</div>
                </div>
              </div>
            )}

            <div className="v-card p-5 space-y-3">
              <div className="font-semibold text-[15px]">{t("supervisor.history")}</div>
              {!summary?.alerts || summary.alerts.length === 0 ? (
                <EmptyState
                  icon={<ShieldCheck size={20} />}
                  title={t("supervisor.empty")}
                  description={t("supervisor.emptyHint")}
                />
              ) : (
                <div className="space-y-2.5">
                  {summary.alerts.map((a: any) => (
                    <div
                      key={a.id}
                      className="p-3.5 rounded-xl bg-[var(--bg-raised)] border border-[var(--border-hairline)] flex flex-col sm:flex-row sm:items-center justify-between gap-2"
                    >
                      <div className="min-w-0">
                        <div className="font-semibold text-[14px] text-[var(--text-primary)] truncate">{a.title}</div>
                        <div className="text-[12.5px] text-[var(--text-secondary)]">{t("supervisor.field")}{a.field_id} · {a.message}
                        </div>
                      </div>
                      <div className="flex items-center gap-2 shrink-0">
                        <StatusBadge tone={a.severity === "urgent" ? "critical" : a.severity === "warning" ? "warn" : "info"}>
                          {a.severity}
                        </StatusBadge>
                        <StatusBadge tone={a.status === "resolved" ? "healthy" : "neutral"}>{a.status}</StatusBadge>
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </div>
          </>
        )}
      </div>
    </AppShell>
  )
}
