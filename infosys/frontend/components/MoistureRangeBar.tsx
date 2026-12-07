import React from "react"

export function MoistureRangeBar({
  moisture,
  low,
  high,
}: {
  moisture: number | null
  low: number
  high: number
}) {
  const val = moisture == null ? 0 : Math.max(0, Math.min(100, moisture))
  const lowPct = Math.max(0, Math.min(100, low))
  const highPct = Math.max(lowPct, Math.min(100, high))
  const inRange = moisture != null && moisture >= low && moisture <= high
  const color =
    moisture == null
      ? "bg-[var(--text-muted)]"
      : inRange
        ? "bg-[var(--status-healthy)]"
        : moisture < low
          ? "bg-[var(--status-critical)]"
          : "bg-[var(--status-info)]"

  return (
    <div className="space-y-1">
      <div className="relative h-2.5 w-full rounded-full bg-[var(--bg-raised)] overflow-hidden">
        <div
          style={{ left: `${lowPct}%`, width: `${Math.max(4, highPct - lowPct)}%` }}
          className="absolute inset-y-0 bg-[var(--accent-soft)] border-x border-[var(--accent)]/30"
          title={`Target ${low}%–${high}%`}
        />
        {moisture != null && (
          <div
            style={{ width: `${val}%` }}
            className={`h-full rounded-full transition-all ${color}`}
          />
        )}
      </div>
      <div className="flex justify-between text-[11px] text-[var(--text-muted)]">
        <span>0%</span>
        <span>Target {low}–{high}%</span>
        <span>100%</span>
      </div>
    </div>
  )
}
