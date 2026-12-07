"use client"

import React, { useEffect, useState } from "react"
import Link from "next/link"
import { AppShell } from "@/components/AppShell"
import { api } from "@/lib/api"
import {
  Sprout,
  Droplets,
  FlaskConical,
  TrendingUp,
  ArrowRight,
  Sparkles,
} from "lucide-react"

export default function GuidancePage() {
  const [items, setItems] = useState<any[]>([])
  const [briefFields, setBriefFields] = useState<any[]>([])
  const [selectedFieldId, setSelectedFieldId] = useState<number | null>(null)
  const [nextCropData, setNextCropData] = useState<any>(null)
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    Promise.all([
      api.get<any[]>("/api/v1/guidance/").catch(() => []),
      api.get<any>("/api/v1/brief/today").catch(() => null),
    ])
      .then(([g, b]) => {
        setItems(Array.isArray(g) ? g : [])
        const bf = b?.fields || []
        setBriefFields(bf)
        if (bf[0]) setSelectedFieldId(bf[0].field_id)
      })
      .finally(() => setLoading(false))
  }, [])

  useEffect(() => {
    if (!selectedFieldId) return
    api
      .get(`/api/v1/agronomy/next-crop/${selectedFieldId}`)
      .then(setNextCropData)
      .catch(() => setNextCropData(null))
  }, [selectedFieldId])

  const briefById = new Map<number, any>(briefFields.map((f) => [f.field_id, f]))

  return (
    <AppShell>
      <div className="space-y-6">
        <div>
          <h1 className="font-editorial text-[26px] font-semibold">Agronomy & Watering Guidance</h1>
          <p className="text-[13.5px] text-[var(--text-secondary)]">
            FAO-56 irrigation advice, automatic crop growth stage tracking, soil pH health, and next-best-crop profit predictor
          </p>
        </div>

        {loading ? (
          <div className="v-card p-6 text-[13.5px]">Loading guidance & ML predictions...</div>
        ) : items.length === 0 ? (
          <div className="v-card p-6 text-[13.5px]">Register a field to receive FAO-56 & ML irrigation guidance.</div>
        ) : (
          <>
            {/* Per-Field Guidance + Growth Stage + Soil pH */}
            <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
              {items.map((g) => {
                const bf = briefById.get(g.field_id)
                const gs = bf?.growth_stage_info
                return (
                  <div key={g.field_id} className="v-card p-5 space-y-3.5">
                    <div className="flex justify-between items-start gap-2">
                      <div>
                        <Link href={`/fields/${g.field_id}`} className="font-semibold text-[16px] hover:underline">
                          {g.field_name}
                        </Link>
                        <div className="text-[12.5px] text-[var(--text-muted)]">
                          {bf?.crop_type || "Crop"} · Target {g.threshold_low}%–{g.threshold_high}%
                          {g.et0_mm != null ? ` · ET0 ${g.et0_mm} mm/day` : ""}
                        </div>
                      </div>
                      <span className="text-[12px] px-2.5 py-0.5 rounded-full bg-[var(--accent-soft)] text-[var(--accent)] font-semibold capitalize shrink-0">
                        {g.action}
                      </span>
                    </div>

                    <p className="text-[13.5px] text-[var(--text-secondary)] leading-relaxed">{g.summary}</p>

                    {/* Automatic Growth Stage Progress */}
                    {gs && (
                      <div className="p-3 rounded-xl bg-[var(--bg-raised)] border border-[var(--border-hairline)] space-y-1.5">
                        <div className="flex items-center justify-between text-[12px]">
                          <span className="font-semibold flex items-center gap-1.5 text-[var(--text-primary)]">
                            <Sprout size={14} className="text-[var(--status-healthy)]" />
                            Stage: {gs.current_stage}
                          </span>
                          <span className="mono text-[var(--text-muted)]">
                            Day {gs.days_since_sowing}/{gs.total_cycle_days} ({gs.progress_pct}%)
                          </span>
                        </div>
                        <div className="h-2 rounded-full bg-[var(--bg-card)] overflow-hidden border border-[var(--border-hairline)]">
                          <div
                            className="h-full bg-[var(--status-healthy)] rounded-full"
                            style={{ width: `${Math.min(100, gs.progress_pct)}%` }}
                          />
                        </div>
                        <div className="text-[11.5px] text-[var(--text-muted)]">
                          Next stage: {gs.next_stage} (~{gs.days_to_next_stage} days)
                        </div>
                      </div>
                    )}

                    {/* Soil pH Card */}
                    {bf?.soil_ph != null && (
                      <div className="flex items-start gap-2.5 text-[12.5px] text-[var(--text-secondary)]">
                        <FlaskConical size={15} className="text-[var(--accent)] mt-0.5 shrink-0" />
                        <div>
                          <span className="font-semibold text-[var(--text-primary)] mono">
                            Soil pH {bf.soil_ph}
                          </span>{" "}
                          ({(bf.soil_ph_status || "optimal").replace("_", " ")}, target {bf.soil_ph_optimal_min}–{bf.soil_ph_optimal_max}).{" "}
                          {bf.soil_ph_advice}
                        </div>
                      </div>
                    )}

                    <div className="pt-1 flex justify-end">
                      <Link
                        href={`/fields/${g.field_id}`}
                        className="inline-flex items-center gap-1 text-[12.5px] font-semibold text-[var(--accent)] hover:underline"
                      >
                        <span>Open Field & Log Data</span>
                        <ArrowRight size={13} />
                      </Link>
                    </div>
                  </div>
                )
              })}
            </div>

            {/* Next-Best-Crop Predictor (Yield + Profit + Soil pH + Water Fit) */}
            <section className="v-card p-5 space-y-4">
              <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
                <div>
                  <div className="flex items-center gap-2">
                    <TrendingUp size={18} className="text-[var(--accent)]" />
                    <h2 className="text-[17px] font-semibold">Next-Best-Crop Rotation & Profit Predictor</h2>
                  </div>
                  <p className="text-[13px] text-[var(--text-secondary)] mt-0.5">
                    Ranked using your field&apos;s soil type, soil pH, water availability, and crop rotation synergy for maximum yield & profit
                  </p>
                </div>
                {briefFields.length > 0 && (
                  <select
                    value={selectedFieldId ?? ""}
                    onChange={(e) => setSelectedFieldId(Number(e.target.value))}
                    className="v-input w-full sm:w-60 text-[13px]"
                  >
                    {briefFields.map((f) => (
                      <option key={f.field_id} value={f.field_id}>
                        {f.field_name} ({f.crop_type})
                      </option>
                    ))}
                  </select>
                )}
              </div>

              {nextCropData?.recommendations?.length > 0 ? (
                <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
                  {nextCropData.recommendations.map((rec: any, idx: number) => (
                    <div
                      key={rec.crop}
                      className={`rounded-xl border p-4 space-y-3 ${
                        idx === 0
                          ? "bg-[var(--accent-soft)]/50 border-[var(--accent)]/40"
                          : "bg-[var(--bg-raised)] border-[var(--border-hairline)]"
                      }`}
                    >
                      <div className="flex items-start justify-between gap-2">
                        <div>
                          <div className="text-[11px] font-semibold uppercase tracking-wide text-[var(--text-muted)]">
                            #{idx + 1} Best Match
                          </div>
                          <div className="font-editorial text-[20px] font-semibold text-[var(--text-primary)]">
                            {rec.crop}
                          </div>
                        </div>
                        <span className="mono text-[13px] font-semibold px-2.5 py-1 rounded-lg bg-[var(--accent)] text-[var(--accent-fg)]">
                          {rec.match_score}% fit
                        </span>
                      </div>

                      <div className="grid grid-cols-2 gap-2 text-[12.5px] pt-1">
                        <div className="p-2 rounded-lg bg-[var(--bg-card)] border border-[var(--border-hairline)]">
                          <div className="text-[11px] text-[var(--text-muted)]">Est. Net Profit</div>
                          <div className="font-semibold mono text-[var(--status-healthy)]">
                            ₹{Number(rec.estimated_profit_inr_acre).toLocaleString()}/ac
                          </div>
                        </div>
                        <div className="p-2 rounded-lg bg-[var(--bg-card)] border border-[var(--border-hairline)]">
                          <div className="text-[11px] text-[var(--text-muted)]">Expected Yield</div>
                          <div className="font-semibold mono">{rec.expected_yield_t_acre} t/acre</div>
                        </div>
                        <div className="p-2 rounded-lg bg-[var(--bg-card)] border border-[var(--border-hairline)]">
                          <div className="text-[11px] text-[var(--text-muted)]">pH Band</div>
                          <div className="font-semibold mono">{rec.ph_range}</div>
                        </div>
                        <div className="p-2 rounded-lg bg-[var(--bg-card)] border border-[var(--border-hairline)]">
                          <div className="text-[11px] text-[var(--text-muted)]">Water Need</div>
                          <div className="font-semibold capitalize">{rec.water_need} ({rec.cycle_days}d)</div>
                        </div>
                      </div>

                      <p className="text-[12.5px] text-[var(--text-secondary)] leading-snug">
                        {rec.agronomic_benefit}
                      </p>
                      {rec.reasons?.length > 0 && (
                        <ul className="space-y-1 text-[12px] text-[var(--text-primary)]">
                          {rec.reasons.map((r: string) => (
                            <li key={r} className="flex items-start gap-1.5">
                              <Sparkles size={12} className="text-[var(--accent)] mt-0.5 shrink-0" />
                              <span>{r}</span>
                            </li>
                          ))}
                        </ul>
                      )}
                    </div>
                  ))}
                </div>
              ) : (
                <div className="text-[13px] text-[var(--text-muted)]">Select a field to view crop rotation predictions.</div>
              )}
            </section>
          </>
        )}
      </div>
    </AppShell>
  )
}
