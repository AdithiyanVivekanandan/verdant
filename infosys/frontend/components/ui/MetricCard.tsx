import React from "react"

export function MetricCard({
  label,
  value,
  sublabel,
  icon,
  tone = "default",
}: {
  label: string
  value: React.ReactNode
  sublabel?: string
  icon?: React.ReactNode
  tone?: "default" | "healthy" | "warn" | "critical" | "info"
}) {
  const toneClass =
    tone === "healthy"
      ? "text-[var(--status-ok-text)]"
      : tone === "warn"
        ? "text-[var(--status-warn-text)]"
        : tone === "critical"
          ? "text-[var(--status-danger-text)]"
          : tone === "info"
            ? "text-[var(--status-info)]"
            : "text-[var(--text-primary)]"

  return (
    <div className="v-card p-4 flex flex-col justify-between gap-2 min-w-0">
      <div className="flex items-center justify-between gap-2">
        <span className="text-[12px] font-medium text-[var(--text-muted)] truncate">{label}</span>
        {icon && <span className="text-[var(--text-muted)] shrink-0">{icon}</span>}
      </div>
      <div className={`text-[24px] sm:text-[26px] font-semibold mono tabular-nums leading-none ${toneClass}`}>
        {value}
      </div>
      {sublabel && (
        <div className="text-[11.5px] text-[var(--text-secondary)] truncate">{sublabel}</div>
      )}
    </div>
  )
}
