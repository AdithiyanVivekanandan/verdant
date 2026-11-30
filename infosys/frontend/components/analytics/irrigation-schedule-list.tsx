"use client"

import Box from "@mui/material/Box"
import { useState } from "react"
import Link from "@/components/ui/link"
import { useTranslation } from "react-i18next"
import {
  CalendarClock,
  CheckCircle2,
  Droplets,
  Loader2,
  SkipForward,
  Timer,
} from "lucide-react"
import { api } from "@/lib/api"
import { Button } from "@/components/ui/button"
import { Badge } from "@/components/ui/badge"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { EmptyState } from "@/components/ui/empty-state"
import { formatDateTime, formatNumber } from "@/lib/utils"
import type { FieldSummary } from "@/lib/types"
import { formatLitres } from "@/components/analytics/water-charts"
import type { IrrigationSchedule } from "@/lib/types"

const PRIORITY_TONE: Record<string, Record<string, string>> = {
  critical: { bgcolor: "error.light", color: "error.dark", borderColor: "error.main" },
  high: { bgcolor: "warning.light", color: "warning.dark", borderColor: "warning.main" },
  medium: { bgcolor: "secondary.light", color: "secondary.dark", borderColor: "secondary.main" },
  low: { bgcolor: "action.hover", color: "text.secondary", borderColor: "divider" },
  uncertain: { bgcolor: "action.hover", color: "text.secondary", borderColor: "divider" },
}

const STATUS_TONE: Record<string, Record<string, string>> = {
  pending: { bgcolor: "action.hover", color: "text.secondary", borderColor: "divider" },
  accepted: { bgcolor: "info.light", color: "info.dark", borderColor: "info.main" },
  completed: { bgcolor: "success.light", color: "success.dark", borderColor: "success.main" },
  skipped: { bgcolor: "action.hover", color: "text.secondary", borderColor: "divider" },
  cancelled: { bgcolor: "action.hover", color: "text.secondary", borderColor: "divider" },
}

export function PriorityBadge({ priority }: { priority: string }) {
  const { t } = useTranslation()
  return (
    <Badge sx={PRIORITY_TONE[priority] || PRIORITY_TONE.low}>
      {t(`schedule.priority.${priority}`)}
    </Badge>
  )
}

export function ScheduleStatusBadge({ status }: { status: string }) {
  const { t } = useTranslation()
  return (
    <Badge sx={STATUS_TONE[status] || STATUS_TONE.pending}>
      {t(`schedule.status.${status}`)}
    </Badge>
  )
}

/**
 * A farmer-facing list of today's irrigation recommendations.
 *
 * Every entry explains why the field is prioritised, and the farmer can
 * accept, skip or complete it. The list never claims to control irrigation
 * equipment.
 */
export function IrrigationScheduleList({
  entries,
  onChanged,
  emptyTitle,
  emptyDescription,
  showDate = false,
  fieldStatuses = [],
}: {
  entries: IrrigationSchedule[]
  onChanged?: () => void
  emptyTitle?: string
  emptyDescription?: string
  showDate?: boolean
  fieldStatuses?: FieldSummary[]
}) {
  const { t, i18n } = useTranslation()
  const [busyId, setBusyId] = useState<number | null>(null)
  const [error, setError] = useState("")
  const [completingId, setCompletingId] = useState<number | null>(null)
  const [volumeDraft, setVolumeDraft] = useState<Record<number, string>>({})
  const [durationDraft, setDurationDraft] = useState<Record<number, string>>({})

  if (entries.length === 0) {
    return (
      <EmptyState
        icon={<CalendarClock style={{"height":"36px","width":"36px"}} />}
        title={emptyTitle || t("schedule.emptyTitle")}
        description={emptyDescription || t("schedule.emptyDescription")}
      />
    )
  }

  async function run(action: () => Promise<unknown>) {
    setError("")
    try {
      await action()
      onChanged?.()
    } catch (err: any) {
      setError(typeof err?.body?.detail === "string" ? err.body.detail : t("errors.somethingWentWrong"))
    }
  }

  async function accept(entry: IrrigationSchedule) {
    setBusyId(entry.id)
    await run(() => api.post(`/api/v1/irrigation/schedule/${entry.id}/accept`))
    setBusyId(null)
  }

  async function skip(entry: IrrigationSchedule) {
    setBusyId(entry.id)
    await run(() => api.post(`/api/v1/irrigation/schedule/${entry.id}/skip`, { reason: t("schedule.skippedByFarmer") }))
    setBusyId(null)
  }

  async function complete(entry: IrrigationSchedule) {
    setBusyId(entry.id)
    const rawVolume = volumeDraft[entry.id]
    const rawDuration = durationDraft[entry.id]
    await run(() =>
      api.post(`/api/v1/irrigation/schedule/${entry.id}/complete`, {
        actual_volume_litres: rawVolume === undefined || rawVolume === "" ? null : Number(rawVolume),
        actual_duration_minutes: rawDuration === undefined || rawDuration === "" ? null : Number(rawDuration),
      })
    )
    setBusyId(null)
    setCompletingId(null)
  }

  return (
    <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"12px"}}}>
      {error && (
        <Box component="div" role="alert" sx={{"borderRadius":"6px","borderColor":"color-mix(in srgb, var(--mui-palette-error-main) 40%, transparent)","borderWidth":1,"backgroundColor":"color-mix(in srgb, var(--mui-palette-error-main) 5%, transparent)","p":"12px","fontSize":14,"color":"var(--mui-palette-error-main)"}}>
          {error}
        </Box>
      )}

      <Box component="ul" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"12px"}}}>
        {entries.map((entry) => {
          const busy = busyId === entry.id
          const isCompleting = completingId === entry.id
          const actionable = entry.status === "pending" || entry.status === "accepted"
          const fieldStatus = fieldStatuses.find((field) => field.id === entry.field_id)
          return (
            <Box component="li"
              key={entry.id}
              sx={{"borderRadius":"6px","borderColor":"var(--mui-palette-divider)","borderWidth":1,"p":"12px"}}
            >
              <Box component="div" sx={{"display":"flex","flexWrap":"wrap","alignItems":"start","justifyContent":"space-between","gap":"8px"}}>
                <Box component="div" sx={{"minWidth":"0px"}}>
                  <Box component="p" sx={{"display":"flex","flexWrap":"wrap","alignItems":"center","gap":"8px","fontWeight":500}}>
                    <Link href={`/fields/${entry.field_id}`} sx={{"&:hover":{"textDecoration":"underline"}}}>
                      {entry.field_name || `#${entry.field_id}`}
                    </Link>
                    <PriorityBadge priority={entry.priority} />
                    <ScheduleStatusBadge status={entry.status} />
                    {showDate && <Box component="span" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{entry.scheduled_date}</Box>}
                  </Box>
                  {entry.reason && (
                    <Box component="p" sx={{"mt":"4px","fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>{entry.reason}</Box>
                  )}
                  {fieldStatus && <Box component="p" sx={{ mt: 0.75, color: "text.secondary", fontSize: 13 }}>
                    {t("common.moisture")}: {fieldStatus.latest_moisture == null ? t("status.sensor_no_readings") : `${formatNumber(fieldStatus.latest_moisture, i18n.language)}%`}
                    {" · "}{t("common.lastUpdated")}: {fieldStatus.last_updated ? formatDateTime(fieldStatus.last_updated, i18n.language) : t("status.sensor_no_readings")}
                  </Box>}
                </Box>
                <Box component="div" sx={{"fontSize":14}}>
                  <Box component="p" sx={{"fontWeight":600}}>
                    {entry.estimated_volume_litres == null
                      ? t("schedule.noVolumeEstimate")
                      : formatLitres(entry.estimated_volume_litres)}
                  </Box>
                  {entry.estimated_duration_minutes != null && (
                    <Box component="p" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
                      <Timer style={{"marginRight":"4px","display":"inline","height":"12px","width":"12px"}} aria-hidden="true" />
                      {formatNumber(entry.estimated_duration_minutes)} {t("common.minutes")}
                    </Box>
                  )}
                  {entry.recommended_start_time && (
                    <Box component="p" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
                      <CalendarClock style={{"marginRight":"4px","display":"inline","height":"12px","width":"12px"}} aria-hidden="true" />
                      {entry.recommended_start_time}
                      {entry.recommended_window_end ? `–${entry.recommended_window_end}` : ""}
                    </Box>
                  )}
                </Box>
              </Box>

              {entry.confidence != null && (
                <Box component="p" sx={{"mt":"8px","fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
                  {t("schedule.confidence")}: {Math.round(entry.confidence * 100)}%
                  {entry.model_version ? ` · ${t("schedule.source")}: ${entry.model_version}` : ""}
                </Box>
              )}

              {entry.status === "completed" && (
                <Box component="p" sx={{"mt":"8px","display":"flex","alignItems":"center","gap":"6px","fontSize":12,"color":"var(--mui-palette-success-main)"}}>
                  <CheckCircle2 style={{}} aria-hidden="true" />
                  {t("schedule.actualWater")}:{" "}
                  {entry.actual_volume_litres == null
                    ? t("schedule.notRecorded")
                    : formatLitres(entry.actual_volume_litres)}
                  {entry.estimated_volume_litres != null && entry.actual_volume_litres != null && (
                    <Box component="span" sx={{"color":"var(--mui-palette-text-secondary)"}}>
                      ({t("schedule.planned")}: {formatLitres(entry.estimated_volume_litres)})
                    </Box>
                  )}
                </Box>
              )}

              {actionable && (
                <Box component="div" sx={{"mt":"12px","& > :not(style) ~ :not(style)":{"marginTop":"12px"},"borderWidth":1,"borderColor":"color-mix(in srgb, var(--mui-palette-divider) 70%, transparent)","pt":"12px"}}>
                  {isCompleting ? (
                    <Box component="div" sx={{"display":"grid","gap":"8px","sm":{"gridTemplateColumns":"repeat(2, minmax(0, 1fr))"}}}>
                      <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"4px"}}}>
                        <Label htmlFor={`volume-${entry.id}`}>{t("schedule.actualVolume")}</Label>
                        <Input
                          id={`volume-${entry.id}`}
                          type="number"
                          min={0}
                          inputMode="decimal"
                          placeholder={t("schedule.volumePlaceholder")}
                          value={volumeDraft[entry.id] ?? ""}
                          onChange={(event) =>
                            setVolumeDraft((current) => ({ ...current, [entry.id]: event.target.value }))
                          }
                        />
                      </Box>
                      <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"4px"}}}>
                        <Label htmlFor={`duration-${entry.id}`}>{t("schedule.actualDuration")}</Label>
                        <Input
                          id={`duration-${entry.id}`}
                          type="number"
                          min={0}
                          inputMode="numeric"
                          placeholder={t("schedule.durationPlaceholder")}
                          value={durationDraft[entry.id] ?? ""}
                          onChange={(event) =>
                            setDurationDraft((current) => ({ ...current, [entry.id]: event.target.value }))
                          }
                        />
                      </Box>
                      <Box component="div" sx={{"display":"flex","gap":"8px"}}>
                        <Button size="sm" loading={busy} onClick={() => complete(entry)}>
                          <Droplets style={{"marginRight":"6px","height":"16px","width":"16px"}} aria-hidden="true" />
                          {t("schedule.saveActual")}
                        </Button>
                        <Button size="sm" variant="ghost" onClick={() => setCompletingId(null)}>
                          {t("common.cancel")}
                        </Button>
                      </Box>
                    </Box>
                  ) : (
                    <Box component="div" sx={{"display":"flex","flexWrap":"wrap","gap":"8px"}}>
                      {entry.status === "pending" && (
                        <Button size="sm" variant="outline" loading={busy} onClick={() => accept(entry)}>
                          <CheckCircle2 style={{"marginRight":"6px","height":"16px","width":"16px"}} aria-hidden="true" />
                          {t("schedule.accept")}
                        </Button>
                      )}
                      <Button size="sm" variant="outline" loading={busy} onClick={() => setCompletingId(entry.id)}>
                        <Droplets style={{"marginRight":"6px","height":"16px","width":"16px"}} aria-hidden="true" />
                        {t("schedule.recordActual")}
                      </Button>
                      <Button size="sm" variant="ghost" loading={busy} onClick={() => skip(entry)}>
                        <SkipForward style={{"marginRight":"6px","height":"16px","width":"16px"}} aria-hidden="true" />
                        {t("schedule.skip")}
                      </Button>
                    </Box>
                  )}
                </Box>
              )}
            </Box>
          )
        })}
      </Box>

      {busyId !== null && (
        <Box component="p" sx={{"display":"flex","alignItems":"center","gap":"8px","fontSize":12,"color":"var(--mui-palette-text-secondary)"}} role="status">
          <Loader2 style={{}} aria-hidden="true" />
          {t("common.saving")}
        </Box>
      )}
    </Box>
  )
}
