"use client"

import React, { useEffect, useState } from "react"
import Link from "next/link"
import { AppShell } from "@/components/AppShell"
import { api } from "@/lib/api"
import { ShieldCheck, AlertTriangle, CheckCircle2, Mail } from "lucide-react"

export default function SupervisorPage() {
  const [summary, setSummary] = useState<any>(null)
  const [opsHealth, setOpsHealth] = useState<any>(null)
  const [error, setError] = useState("")
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    Promise.all([
      api.get("/api/v1/supervisor/notification-summary"),
      api.get("/api/v1/ops/notification-health").catch(() => null),
    ])
      .then(([s, h]) => {
        setSummary(s)
        setOpsHealth(h)
      })
      .catch((e: any) => setError(e?.message || "Supervisor access required."))
      .finally(() => setLoading(false))
  }, [])

  return (
    <AppShell>
      <div className="space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h1 className="font-editorial text-[26px] font-semibold flex items-center gap-2">
              <ShieldCheck size={24} className="text-[var(--accent)]" />
              Supervisor Alert Overview
            </h1>
            <p className="text-[13.5px] text-[var(--text-secondary)]">
              Authorized farm alerts, critical escalations, and email/SMS delivery health
            </p>
          </div>
          <Link href="/settings" className="v-btn-secondary py-2 px-3 text-[13px]">
            <Mail size={14} />
            <span>Email Preferences</span>
          </Link>
        </div>

        {loading ? (
          <div className="v-card p-6 text-[13.5px]">Loading supervisor summary...</div>
        ) : error ? (
          <div className="v-card p-6 space-y-2">
            <div className="font-semibold text-[15px]">Supervisor Scope</div>
            <p className="text-[13.5px] text-[var(--text-secondary)]">{error}</p>
          </div>
        ) : (
          <>
            <div className="grid grid-cols-2 lg:grid-cols-4 gap-3 sm:gap-4">
              <div className="v-card p-4">
                <div className="text-[12px] text-[var(--text-muted)]">Assigned Farmers</div>
                <div className="text-[24px] font-semibold mono mt-1">{summary?.assigned_farmers ?? 0}</div>
              </div>
              <div className="v-card p-4">
                <div className="text-[12px] text-[var(--text-muted)]">Critical Unresolved</div>
                <div className="text-[24px] font-semibold mono mt-1 text-[var(--status-danger-text)]">
                  {summary?.critical_unresolved ?? 0}
                </div>
              </div>
              <div className="v-card p-4">
                <div className="text-[12px] text-[var(--text-muted)]">Active Unresolved</div>
                <div className="text-[24px] font-semibold mono mt-1 text-[var(--status-warn-text)]">
                  {summary?.active_unresolved ?? 0}
                </div>
              </div>
              <div className="v-card p-4">
                <div className="text-[12px] text-[var(--text-muted)]">Jobs Delivered</div>
                <div className="text-[24px] font-semibold mono mt-1 text-[var(--status-ok-text)]">
                  {summary?.delivery_summary?.delivered ?? 0} / {summary?.delivery_summary?.total_jobs ?? 0}
                </div>
              </div>
            </div>

            {opsHealth && (
              <div className="v-card p-5 space-y-2">
                <div className="font-semibold text-[15px]">Queue & Provider Health</div>
                <div className="grid grid-cols-2 sm:grid-cols-4 gap-3 text-[13px] mono">
                  <div className="p-3 rounded-xl bg-[var(--bg-raised)]">Queue Depth: {opsHealth.queue_depth}</div>
                  <div className="p-3 rounded-xl bg-[var(--bg-raised)]">Retrying: {opsHealth.jobs_retrying}</div>
                  <div className="p-3 rounded-xl bg-[var(--bg-raised)]">Dead Letter: {opsHealth.dead_letter_count}</div>
                  <div className="p-3 rounded-xl bg-[var(--bg-raised)]">Avg Latency: {opsHealth.avg_delivery_latency_seconds}s</div>
                </div>
              </div>
            )}

            <div className="v-card p-5 space-y-3">
              <div className="font-semibold text-[15px]">Authorized Farm Alert History</div>
              {summary?.alerts?.length === 0 ? (
                <div className="text-[13px] text-[var(--text-muted)]">No alerts in your assigned scope.</div>
              ) : (
                <div className="space-y-2.5">
                  {summary.alerts.map((a: any) => (
                    <div key={a.id} className="p-3.5 rounded-xl bg-[var(--bg-raised)] border border-[var(--border-hairline)] flex flex-col sm:flex-row sm:items-center justify-between gap-2">
                      <div className="space-y-0.5">
                        <div className="font-semibold text-[14px] flex items-center gap-1.5">
                          {a.status === "resolved" ? (
                            <CheckCircle2 size={15} className="text-[var(--status-healthy)]" />
                          ) : (
                            <AlertTriangle size={15} className="text-[var(--status-warning)]" />
                          )}
                          <span>{a.title}</span>
                        </div>
                        <div className="text-[12.5px] text-[var(--text-secondary)]">{a.description}</div>
                      </div>
                      <span className="mono text-[11.5px] px-2.5 py-1 rounded bg-[var(--bg-card)] capitalize shrink-0">
                        {a.severity} · {a.status}
                      </span>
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
