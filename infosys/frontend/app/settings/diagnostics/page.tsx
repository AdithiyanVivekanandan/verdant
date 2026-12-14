"use client"

import { useI18n } from "@/lib/i18n"

import React, { useCallback, useEffect, useState } from "react"
import { AppShell } from "@/components/AppShell"
import { PageHeader } from "@/components/ui/PageHeader"
import { StatusBadge } from "@/components/ui/StatusBadge"
import { CardSkeleton } from "@/components/ui/Skeleton"
import { ErrorState } from "@/components/ui/ErrorState"
import { api } from "@/lib/api"
import { Cpu, Database, RefreshCw, Sparkles } from "lucide-react"

export default function DiagnosticsPage() {
  const { t } = useI18n()
  const [health, setHealth] = useState<any>(null)
  const [ai, setAi] = useState<any>(null)
  const [ml, setMl] = useState<any>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState("")

  const load = useCallback(async () => {
    setLoading(true)
    setError("")
    try {
      const [h, a, m] = await Promise.all([
        api.get("/api/v1/health/detailed").catch(() => null),
        api.get("/api/v1/copilot/diagnostics").catch(() => null),
        api.get("/api/v1/ml/models/status").catch(() => null),
      ])
      setHealth(h)
      setAi(a)
      setMl(m)
      if (!h && !a && !m) {
        setError("diagnostics.error")
      }
    } catch (err: any) {
      setError("diagnostics.error")
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    load()
  }, [load])

  return (
    <AppShell>
      <div className="max-w-3xl space-y-5">
        <PageHeader
          title={t("diagnostics.title")}
          subtitle={t("diagnostics.hint")}
          backHref="/settings"
          backLabel={t("nav.settings")}
          actions={
            <button type="button" onClick={load} className="v-btn-secondary min-h-[40px] px-3.5 text-[13px]">
              <RefreshCw size={14} className={loading ? "animate-spin" : ""} />
              <span>{t("nav.refresh")}</span>
            </button>
          }
        />

        {error && <ErrorState message={t(error)} onRetry={load} />}

        {loading ? (
          <div className="space-y-4">
            <CardSkeleton lines={3} />
            <CardSkeleton lines={3} />
          </div>
        ) : (
          <div className="space-y-4">
            <div className="v-card p-5 space-y-3">
              <div className="flex items-center justify-between gap-2">
                <div className="flex items-center gap-2 font-semibold text-[15px]">
                  <Database size={17} className="text-[var(--accent)]" />
                  <span>{t("diagnostics.backend")}</span>
                </div>
                <StatusBadge tone={health?.status === "healthy" || health?.status === "ok" ? "healthy" : "warn"}>
                  {health?.status || "unknown"}
                </StatusBadge>
              </div>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 text-[13px]">
                <div className="p-3 rounded-xl bg-[var(--bg-raised)]">
                  <div className="text-[var(--text-muted)] text-[12px]">{t("diagnostics.primary")}</div>
                  <div className="font-semibold mono mt-0.5">{typeof health?.database === "string" ? health.database : health?.status || "connected"}</div>
                </div>
                <div className="p-3 rounded-xl bg-[var(--bg-raised)]">
                  <div className="text-[var(--text-muted)] text-[12px]">{t("diagnostics.telemetry")}</div>
                  <div className="font-semibold mono mt-0.5">{health?.timescaledb?.status || (typeof health?.timescaledb === "string" ? health.timescaledb : "checked")}</div>
                </div>
              </div>
            </div>

            <div className="v-card p-5 space-y-3">
              <div className="flex items-center justify-between gap-2">
                <div className="flex items-center gap-2 font-semibold text-[15px]">
                  <Sparkles size={17} className="text-[var(--accent)]" />
                  <span>{t("diagnostics.ai")}</span>
                </div>
                <StatusBadge tone={ai ? "healthy" : "neutral"}>{ai ? "configured" : "unavailable"}</StatusBadge>
              </div>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 text-[13px]">
                <div className="p-3 rounded-xl bg-[var(--bg-raised)]">
                  <div className="text-[var(--text-muted)] text-[12px]">{t("diagnostics.provider")}</div>
                  <div className="font-semibold mono mt-0.5">{String(ai?.active_provider || ai?.provider || "auto")}</div>
                </div>
                <div className="p-3 rounded-xl bg-[var(--bg-raised)]">
                  <div className="text-[var(--text-muted)] text-[12px]">{t("diagnostics.status")}</div>
                  <div className="font-semibold mono mt-0.5">{String(ai?.status || (ai ? "ready" : "unavailable"))}</div>
                </div>
              </div>
            </div>

            <div className="v-card p-5 space-y-3">
              <div className="flex items-center justify-between gap-2">
                <div className="flex items-center gap-2 font-semibold text-[15px]">
                  <Cpu size={17} className="text-[var(--accent)]" />
                  <span>{t("diagnostics.model")}</span>
                </div>
                <StatusBadge tone={ml?.status === "ready" || ml?.status === "trained" ? "healthy" : "info"}>
                  {String(ml?.status || "unknown")}
                </StatusBadge>
              </div>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 text-[13px]">
                <div className="p-3 rounded-xl bg-[var(--bg-raised)]">
                  <div className="text-[var(--text-muted)] text-[12px]">{t("diagnostics.modelName")}</div>
                  <div className="font-semibold mono mt-0.5">{String(ml?.model_name || "GradientBoosting")}</div>
                </div>
                <div className="p-3 rounded-xl bg-[var(--bg-raised)]">
                  <div className="text-[var(--text-muted)] text-[12px]">{t("diagnostics.modelVersion")}</div>
                  <div className="font-semibold mono mt-0.5">{String(ml?.model_version ?? "Unavailable")}</div>
                </div>
              </div>
            </div>
          </div>
        )}
      </div>
    </AppShell>
  )
}
