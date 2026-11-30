import type { FieldStatus, Freshness } from "@/lib/types"

export const STATUS_ORDER: FieldStatus[] = [
  "critical",
  "needs_review",
  "stale",
  "sensor_unavailable",
  "no_data",
  "healthy",
]

export const STATUS_TONE = {
  critical: { bgcolor: "error.light", color: "error.dark", borderColor: "error.main" },
  needs_review: { bgcolor: "warning.light", color: "warning.dark", borderColor: "warning.main" },
  stale: { bgcolor: "action.hover", color: "text.secondary", borderColor: "divider" },
  sensor_unavailable: { bgcolor: "warning.light", color: "warning.dark", borderColor: "warning.main" },
  no_data: { bgcolor: "action.hover", color: "text.secondary", borderColor: "divider" },
  healthy: { bgcolor: "success.light", color: "success.dark", borderColor: "success.main" },
}

export const STATUS_DOT = {
  critical: { bgcolor: "error.main" },
  needs_review: { bgcolor: "warning.main" },
  stale: { bgcolor: "text.secondary" },
  sensor_unavailable: { bgcolor: "warning.main" },
  no_data: { bgcolor: "text.secondary" },
  healthy: { bgcolor: "success.main" },
}

export const FRESHNESS_TONE = {
  fresh: { bgcolor: "success.light", color: "success.dark", borderColor: "success.main" },
  delayed: { bgcolor: "warning.light", color: "warning.dark", borderColor: "warning.main" },
  stale: { bgcolor: "error.light", color: "error.dark", borderColor: "error.main" },
  missing: { bgcolor: "action.hover", color: "text.secondary", borderColor: "divider" },
}

export function statusLabel(t: (key: string) => string, status: string): string {
  const key = `status.${status}`
  return t(key)
}

export function freshnessLabel(t: (key: string) => string, freshness: string): string {
  return t(`freshness.${freshness}`)
}

export function ageLabel(
  t: (key: string, opts?: Record<string, unknown>) => string,
  ageHours: number | null | undefined
): string {
  if (ageHours == null) return t("freshness.missing")
  if (ageHours < 1) {
    const minutes = Math.max(1, Math.round(ageHours * 60))
    return t("common.minutesAgo", { count: minutes })
  }
  if (ageHours < 48) return t("common.hoursAgo", { count: Math.round(ageHours) })
  return t("common.daysAgo", { count: Math.round(ageHours / 24) })
}

export function isAttention(status: string): boolean {
  return status === "critical" || status === "needs_review" || status === "stale" || status === "sensor_unavailable" || status === "no_data"
}
