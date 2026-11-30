import type { Field } from "@/lib/types"

const STORAGE_KEY = "farm-dashboard-selected-field"

export function getSelectedFieldId() {
  if (typeof window === "undefined") return ""
  return window.localStorage.getItem(STORAGE_KEY) || ""
}

export function setSelectedFieldId(fieldId: string) {
  if (typeof window === "undefined") return
  window.localStorage.setItem(STORAGE_KEY, fieldId)
}

export function fieldLocationLabel(field: Pick<Field, "village" | "district" | "state" | "location">) {
  const locality = [field.village, field.district, field.state].filter(Boolean)
  const parts = locality.length ? locality : [field.location].filter(Boolean)
  return parts.length ? [...parts, "India"].join(", ") : ""
}
