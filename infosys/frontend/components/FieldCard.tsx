"use client"

import { useI18n } from "@/lib/i18n"
import React from "react"
import Link from "next/link"
import { ArrowRight } from "lucide-react"
import { MoistureRangeBar } from "@/components/MoistureRangeBar"
import { StatusBadge, mapFieldStatusToTone } from "@/components/ui/StatusBadge"

export interface FieldSummaryItem {
  id: number | string
  field_name: string
  crop_type: string
  soil_type: string
  area_acres: number | string
  status?: string
  status_reason?: string
  latest_moisture?: number | null
  target_low?: number
  target_high?: number
}

export function FieldCard({ field }: { field: FieldSummaryItem }) {
  const { t } = useI18n()
  const low = typeof field.target_low === "number" ? field.target_low : 28
  const high = typeof field.target_high === "number" ? field.target_high : 50
  const tone = mapFieldStatusToTone(field.status)

  return (
    <Link
      href={`/fields/${field.id}`}
      className="v-card p-5 hover:border-[var(--accent)] transition-all flex flex-col justify-between gap-3.5 group"
    >
      <div className="space-y-2">
        <div className="flex items-start justify-between gap-2">
          <div className="min-w-0">
            <h2 className="font-semibold text-[16px] text-[var(--text-primary)] truncate group-hover:text-[var(--accent)] transition-colors">
              {field.field_name}
            </h2>
            <p className="text-[12.5px] text-[var(--text-secondary)] truncate mt-0.5">
              {t(`crop.${field.crop_type.toLowerCase()}`, field.crop_type)} · {field.soil_type} · {field.area_acres} {t("card.acres")} </p>
          </div>
          <StatusBadge tone={tone}>{t(`field.status.${field.status || "active"}`, field.status || t("common.active"))}</StatusBadge>
        </div>

        <MoistureRangeBar
          moisture={field.latest_moisture ?? null}
          low={low}
          high={high}
        />
      </div>

      <div className="flex items-center justify-between gap-2 pt-1 border-t border-[var(--border-hairline)] text-[12.5px]">
        <span className="text-[var(--text-muted)] truncate">
          {field.status_reason || (field.latest_moisture != null ? `${field.latest_moisture}% moisture` : t("card.noReading"))}
        </span>
        <span className="inline-flex items-center gap-1 font-semibold text-[var(--accent)] shrink-0">
          <span>{t("card.open")}</span>
          <ArrowRight size={13} />
        </span>
      </div>
    </Link>
  )
}
