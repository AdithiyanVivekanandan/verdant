export const formatDate = (iso?: string | null, locale = "en"): string => {
  if (!iso) return "—"
  const d = new Date(iso)
  if (isNaN(d.getTime())) return "—"
  const map: Record<string, string> = {
    en: "en-US",
    hi: "hi-IN",
    kn: "kn-IN",
    ta: "ta-IN",
  }
  return d.toLocaleDateString(map[locale] || "en-US", {
    year: "numeric",
    month: "short",
    day: "numeric",
  })
}

export const formatDateTime = (iso?: string | null, locale = "en"): string => {
  if (!iso) return "—"
  const d = new Date(iso)
  if (isNaN(d.getTime())) return "—"
  const map: Record<string, string> = {
    en: "en-US",
    hi: "hi-IN",
    kn: "kn-IN",
    ta: "ta-IN",
  }
  return d.toLocaleString(map[locale] || "en-US", {
    year: "numeric",
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  })
}

export const formatNumber = (n: number | null | undefined, locale = "en"): string => {
  if (n == null) return "—"
  const map: Record<string, string> = {
    en: "en-US",
    hi: "hi-IN",
    kn: "kn-IN",
    ta: "ta-IN",
  }
  return n.toLocaleString(map[locale] || "en-US")
}

export const moistureConditionLabel = (
  moisture: number | null | undefined,
  t: (key: string) => string
): { label: string; color: string } => {
  if (moisture == null) return { label: t("common.unknown"), color: "text.secondary" }
  if (moisture < 30) return { label: t("common.lowMoisture"), color: "error.main" }
  if (moisture < 45) return { label: t("common.moderateMoisture"), color: "warning.main" }
  if (moisture <= 75) return { label: t("common.healthyMoisture"), color: "success.main" }
  return { label: t("common.highMoisture"), color: "info.main" }
}

export const moistureConditionColor = (
  moisture: number | null | undefined
): { backgroundColor: string } => {
  if (moisture == null) return { backgroundColor: "action.hover" }
  if (moisture < 30) return { backgroundColor: "error.light" }
  if (moisture < 45) return { backgroundColor: "warning.light" }
  if (moisture <= 75) return { backgroundColor: "success.light" }
  return { backgroundColor: "info.light" }
}
