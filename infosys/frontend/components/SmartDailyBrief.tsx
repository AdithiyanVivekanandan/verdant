"use client"

import React, { useState } from "react"
import Link from "next/link"
import {
  ChevronDown,
  ChevronUp,
  Droplets,
  Sprout,
  CloudRain,
  FlaskConical,
  AlertTriangle,
  CheckCircle2,
  ArrowRight,
  Volume2,
  Square,
} from "lucide-react"

export interface BriefFieldCard {
  field_id: number
  field_name: string
  crop_type: string
  growth_stage?: string
  growth_stage_info?: {
    current_stage: string
    days_since_sowing: number
    total_cycle_days: number
    progress_pct: number
    auto_tracked: boolean
  }
  status_code: string
  decision_label: string
  current_moisture_pct: number | null
  threshold_low: number
  threshold_high: number
  recommended_litres: number
  recommended_mm: number
  requires_attention: boolean
  soil_ph?: number | null
  soil_ph_status?: string | null
  rain_128h_mm?: number
  latest_rain_prob?: number
  latest_disease?: {
    label: string
    confidence: number
    severity?: string
  } | null
  brief_lines?: string[]
}

export function SmartDailyBrief({
  headline,
  generatedAt,
  fields,
}: {
  headline: string
  generatedAt?: string
  fields: BriefFieldCard[]
}) {
  const [expanded, setExpanded] = useState(false)
  const [speaking, setSpeaking] = useState(false)

  if (!fields || fields.length === 0) {
    return null
  }

  const primary = fields[0]
  const rest = fields.slice(1)

  function toggleSpeak() {
    if (typeof window === "undefined" || !("speechSynthesis" in window)) return
    if (speaking) {
      window.speechSynthesis.cancel()
      setSpeaking(false)
      return
    }
    const lines = [headline, `${primary.field_name}, ${primary.crop_type}.`, ...(primary.brief_lines || [])]
    const utter = new SpeechSynthesisUtterance(lines.join(" "))
    utter.lang = "en-IN"
    utter.rate = 0.96
    utter.onend = () => setSpeaking(false)
    utter.onerror = () => setSpeaking(false)
    setSpeaking(true)
    window.speechSynthesis.speak(utter)
  }

  function renderFieldBriefCard(f: BriefFieldCard, isPrimary: boolean) {
    const hasDisease = f.latest_disease && !f.latest_disease.label.toLowerCase().includes("healthy")
    const lines = f.brief_lines && f.brief_lines.length > 0 ? f.brief_lines : [f.decision_label]
    return (
      <div
        key={f.field_id}
        className={`rounded-xl border p-4 transition-colors ${
          isPrimary
            ? "bg-[var(--bg-raised)] border-[var(--border-strong)]"
            : "bg-[var(--bg-card)] border-[var(--border-hairline)]"
        }`}
      >
        <div className="flex flex-wrap items-center justify-between gap-2 mb-2.5">
          <div className="flex items-center gap-2 min-w-0">
            {f.requires_attention ? (
              <AlertTriangle size={16} className="text-[var(--status-warning)] shrink-0" />
            ) : (
              <CheckCircle2 size={16} className="text-[var(--status-healthy)] shrink-0" />
            )}
            <span className="font-semibold text-[15px] text-[var(--text-primary)] truncate">
              {f.field_name}
            </span>
            <span className="text-[12px] px-2 py-0.5 rounded-md bg-[var(--accent-soft)] text-[var(--accent)] font-medium">
              {f.crop_type}
            </span>
            {isPrimary && (
              <span className="text-[11px] font-semibold px-2 py-0.5 rounded-md bg-[var(--status-warn-bg)] text-[var(--status-warn-text)]">
                Top Priority
              </span>
            )}
          </div>
          <Link
            href={`/fields/${f.field_id}`}
            className="inline-flex items-center gap-1 text-[12.5px] font-semibold text-[var(--accent)] hover:underline shrink-0"
          >
            <span>Open Field</span>
            <ArrowRight size={13} />
          </Link>
        </div>

        {/* 3-4 line concise daily brief */}
        <div className="space-y-1.5 text-[13px] text-[var(--text-secondary)] leading-snug">
          <div className="flex items-start gap-2">
            <Droplets size={14} className="text-[var(--accent)] mt-0.5 shrink-0" />
            <span>{lines[0]}</span>
          </div>
          {lines[1] && (
            <div className="flex items-start gap-2">
              <Sprout size={14} className="text-[var(--status-healthy)] mt-0.5 shrink-0" />
              <span>{lines[1]}</span>
            </div>
          )}
          {lines[2] && (
            <div className="flex items-start gap-2">
              <CloudRain size={14} className="text-[#0284C7] mt-0.5 shrink-0" />
              <span>{lines[2]}</span>
            </div>
          )}
          {lines[3] && (
            <div className="flex items-start gap-2">
              <FlaskConical
                size={14}
                className={`${hasDisease ? "text-[var(--status-critical)]" : "text-[var(--text-muted)]"} mt-0.5 shrink-0`}
              />
              <span className={hasDisease ? "text-[var(--status-critical)] font-medium" : ""}>{lines[3]}</span>
            </div>
          )}
        </div>
      </div>
    )
  }

  return (
    <section className="v-card p-5 space-y-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="space-y-1 min-w-0">
          <div className="flex items-center gap-2">
            <h2 className="text-[17px] font-semibold text-[var(--text-primary)]">Smart Daily Brief</h2>
            <span className="text-[11px] mono px-2 py-0.5 rounded bg-[var(--accent-soft)] text-[var(--accent)] font-medium">
              Live
            </span>
          </div>
          <p className="text-[13.5px] text-[var(--text-secondary)]">{headline}</p>
        </div>

        <div className="flex items-center gap-2 shrink-0">
          <button
            type="button"
            onClick={toggleSpeak}
            className="v-btn-ghost text-[12.5px] py-1.5 px-2.5"
            title="Listen to daily brief"
          >
            {speaking ? <Square size={14} /> : <Volume2 size={14} />}
            <span>{speaking ? "Stop" : "Listen"}</span>
          </button>
          {rest.length > 0 && (
            <button
              type="button"
              onClick={() => setExpanded((v) => !v)}
              className="v-btn-secondary text-[12.5px] py-1.5 px-3"
            >
              <span>{expanded ? "Show top field only" : `Expand all fields (${fields.length})`}</span>
              {expanded ? <ChevronUp size={15} /> : <ChevronDown size={15} />}
            </button>
          )}
        </div>
      </div>

      {/* Primary Priority Field (Always visible) */}
      {renderFieldBriefCard(primary, true)}

      {/* Expanded remaining fields */}
      {expanded && rest.length > 0 && (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-3 pt-1">
          {rest.map((f) => renderFieldBriefCard(f, false))}
        </div>
      )}

      {generatedAt && (
        <div className="text-[11px] mono text-[var(--text-muted)]">
          Updated {new Date(generatedAt).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })} · Aggregating moisture, growth stage, irrigation, 128h rain, soil pH & pathology scans
        </div>
      )}
    </section>
  )
}
