"use client"

import Box from "@mui/material/Box"
import Link from "@/components/ui/link"
import { useTranslation } from "react-i18next"
import { Droplets, MapPin, Radio, Clock } from "lucide-react"
import { Card } from "@/components/ui/card"
import { StatusBadge } from "@/components/fields/status-badge"
import { ageLabel } from "@/lib/status"
import { formatNumber } from "@/lib/utils"
import type { FieldSummary } from "@/lib/types"

export function FieldCard({ field, location, growthStage }: { field: FieldSummary; location?: string; growthStage?: string | null }) {
  const { t, i18n } = useTranslation()
  const hasReading = field.latest_moisture != null
  const band =
    field.threshold_low != null && field.threshold_high != null
      ? `${formatNumber(field.threshold_low, i18n.language)}–${formatNumber(field.threshold_high, i18n.language)}%`
      : null

  return (
    <Link
      href={`/fields/${field.id}`}
      sx={{"display":"block","borderRadius":"8px"}}
    >
      <Card sx={{ height: "100%", p: 2, transition: "transform 180ms ease, box-shadow 180ms ease", "&:hover": { transform: "translateY(-2px)", boxShadow: 3, borderColor: "primary.main" }, "@media (prefers-reduced-motion: reduce)": { transition: "none", "&:hover": { transform: "none" } } }}>
        <Box component="div" sx={{"display":"flex","alignItems":"start","justifyContent":"space-between","gap":"12px"}}>
          <Box component="div" sx={{"minWidth":"0px"}}>
            <Box component="h3" sx={{"overflow":"hidden","textOverflow":"ellipsis","whiteSpace":"nowrap","fontWeight":600}}>{field.field_name}</Box>
            <Box component="p" sx={{"mt":"2px","overflow":"hidden","textOverflow":"ellipsis","whiteSpace":"nowrap","fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
              {field.crop_type} · {field.area_acres} {t("common.acres")}
            </Box>
            {(location || growthStage) && <Box component="p" sx={{ mt: 0.5, display: "flex", alignItems: "center", gap: 0.5, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap", fontSize: 13, color: "text.secondary" }}>
              {location && <><MapPin size={14} aria-hidden="true" />{location}</>}{growthStage && <>{location ? " · " : ""}{growthStage}</>}
            </Box>}
          </Box>
          <StatusBadge status={field.status} />
        </Box>

        <Box component="div" sx={{"mt":"16px","display":"flex","alignItems":"end","justifyContent":"space-between","gap":"12px"}}>
          <Box component="div">
            <Box component="div" sx={{"display":"flex","alignItems":"baseline","gap":"4px"}}>
              <Box component="span" sx={{"fontSize":24,"fontWeight":700}}>
                {hasReading ? formatNumber(field.latest_moisture, i18n.language) : "—"}
              </Box>
              {hasReading && <Box component="span" sx={{"fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>%</Box>}
            </Box>
            <Box component="p" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{t("common.moisture")}</Box>
          </Box>
          {band && (
            <Box component="p" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
              {t("guidance.targetBand")}
              <Box component="span" sx={{"display":"block","fontWeight":500,"color":"var(--mui-palette-text-primary)"}}>{band}</Box>
            </Box>
          )}
        </Box>

        <Box component="dl" sx={{"mt":"16px","& > :not(style) ~ :not(style)":{"marginTop":"6px"},"fontSize":12}}>
          <Box component="div" sx={{"display":"flex","alignItems":"center","gap":"8px","color":"var(--mui-palette-text-secondary)"}}>
            <Radio style={{"flexShrink":0}} aria-hidden="true" />
            <Box component="dt" sx={{"position":"absolute","width":1,"height":1,"padding":0,"margin":-1,"overflow":"hidden","clip":"rect(0, 0, 0, 0)","whiteSpace":"nowrap","border":0}}>{t("common.sensor")}</Box>
            <Box component="dd">{field.sensor_identifier || t("fields.card.noSensor")}</Box>
          </Box>
          <Box component="div" sx={{"display":"flex","alignItems":"center","gap":"8px","color":"var(--mui-palette-text-secondary)"}}>
            <Clock style={{"flexShrink":0}} aria-hidden="true" />
            <Box component="dt" sx={{"position":"absolute","width":1,"height":1,"padding":0,"margin":-1,"overflow":"hidden","clip":"rect(0, 0, 0, 0)","whiteSpace":"nowrap","border":0}}>{t("common.lastUpdated")}</Box>
            <Box component="dd">
              {hasReading
                ? `${t("fieldDetail.lastReading")}: ${ageLabel(t, field.age_hours)}`
                : t("status.sensor_no_readings")}
            </Box>
          </Box>
          {field.status_reason === "above_band" && field.latest_moisture != null && (
            <Box component="div" sx={{"display":"flex","alignItems":"center","gap":"8px","color":"var(--mui-palette-text-secondary)"}}>
              <Droplets style={{"flexShrink":0}} aria-hidden="true" />
              <Box component="dd">{t("status.above_band")}</Box>
            </Box>
          )}
          {field.status_reason === "below_band" && (
            <Box component="div" sx={{"display":"flex","alignItems":"center","gap":"8px","color":"var(--mui-palette-text-secondary)"}}>
              <Droplets style={{"flexShrink":0}} aria-hidden="true" />
              <Box component="dd">{t("status.below_band")}</Box>
            </Box>
          )}
        </Box>
      </Card>
    </Link>
  )
}
