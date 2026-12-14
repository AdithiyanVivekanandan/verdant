import React from "react"

export type StatusTone = "healthy" | "warn" | "critical" | "info" | "neutral"

export function StatusBadge({
  tone = "neutral",
  children,
}: {
  tone?: StatusTone
  children: React.ReactNode
}) {
  const cls =
    tone === "healthy"
      ? "bg-[var(--status-ok-bg)] text-[var(--status-ok-text)]"
      : tone === "warn"
        ? "bg-[var(--status-warn-bg)] text-[var(--status-warn-text)]"
        : tone === "critical"
          ? "bg-[var(--status-danger-bg)] text-[var(--status-danger-text)]"
          : tone === "info"
            ? "bg-[var(--accent-soft)] text-[var(--accent)]"
            : "bg-[var(--bg-raised)] text-[var(--text-secondary)]"

  return (
    <span className={`inline-flex items-center gap-1 px-2.5 py-0.5 rounded-full text-[11.5px] font-semibold whitespace-nowrap ${cls}`}>
      {children}
    </span>
  )
}

export function mapFieldStatusToTone(status?: string): StatusTone {
  const s = (status || "").toLowerCase()
  if (s.includes("healthy") || s.includes("ok") || s.includes("optimal")) return "healthy"
  if (s.includes("critical") || s.includes("dry") || s.includes("urgent") || s.includes("water")) return "critical"
  if (s.includes("stale") || s.includes("warn") || s.includes("attention")) return "warn"
  if (s.includes("wet") || s.includes("rain") || s.includes("excess")) return "info"
  return "neutral"
}
