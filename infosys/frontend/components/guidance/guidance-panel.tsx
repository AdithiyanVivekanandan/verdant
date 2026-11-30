"use client"

import Box from "@mui/material/Box"
import { useTranslation } from "react-i18next"
import { AlertTriangle, CheckCircle2, CircleHelp, Info, ShieldAlert } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { useLanguage } from "@/components/layout/i18n-provider"
import { ageLabel } from "@/lib/status"
import { formatDateTime, formatNumber } from "@/lib/utils"
import type { Guidance } from "@/lib/types"

const CONFIDENCE_KEY: Record<string, string> = {
  high: "guidance.confidenceHigh",
  medium: "guidance.confidenceMedium",
  low: "guidance.confidenceLow",
}

export function GuidancePanel({ guidance, headingLevel = 2 }: { guidance: Guidance; headingLevel?: 2 | 3 }) {
  const { t, i18n } = useTranslation()
  const { language } = useLanguage()
  const Heading = headingLevel === 2 ? "h2" : "h3"
  const statusIcon =
    guidance.status === "critical" ? (
      <ShieldAlert style={{"height":"20px","width":"20px","color":"var(--mui-palette-error-main)"}} aria-hidden="true" />
    ) : guidance.status === "healthy" ? (
      <CheckCircle2 style={{"height":"20px","width":"20px","color":"var(--mui-palette-success-main)"}} aria-hidden="true" />
    ) : (
      <AlertTriangle style={{"height":"20px","width":"20px","color":"var(--mui-palette-warning-main)"}} aria-hidden="true" />
    )

  return (
    <Box component="section" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"16px"}}} aria-labelledby={`guidance-${guidance.field_id}`}>
      <Box component="div" sx={{"display":"flex","flexWrap":"wrap","alignItems":"start","justifyContent":"space-between","gap":"12px"}}>
        <Box component="div" sx={{"display":"flex","alignItems":"start","gap":"12px"}}>
          {statusIcon}
          <Box component="div">
            <Box component={Heading} id={`guidance-${guidance.field_id}`} sx={{"fontSize":18,"fontWeight":600}}>
              {guidance.headline}
            </Box>
            <Box component="p" sx={{"mt":"4px","fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>
              {t("guidance.forField", { field: guidance.field_name })} ·{" "}
              {t("guidance.generated")} {formatDateTime(guidance.generated_at, i18n.language)}
            </Box>
          </Box>
        </Box>
        <Badge variant={guidance.status === "critical" ? "destructive" : guidance.status === "healthy" ? "healthy" : "caution"}>
          {t(CONFIDENCE_KEY[guidance.confidence] || "guidance.confidenceLow")} {t("guidance.confidence")}
        </Badge>
      </Box>

      <Box component="div" sx={{"borderRadius":"6px","borderColor":"var(--mui-palette-divider)","borderWidth":1,"backgroundColor":"color-mix(in srgb, var(--mui-palette-action-hover) 30%, transparent)","p":"12px"}}>
        <Box component="p" sx={{"fontSize":14}}>
          <Box component="span" sx={{"fontWeight":600}}>{t("common.why")}: </Box>
          {guidance.explanation}
        </Box>
      </Box>

      <Box component="div">
        <Box component="p" sx={{"fontSize":14,"fontWeight":600}}>{t("common.whatToDo")}</Box>
        <Box component="ul" sx={{"mt":"8px","& > :not(style) ~ :not(style)":{"marginTop":"6px"},"fontSize":14}}>
          {guidance.actions.map((action) => (
            <Box component="li" key={action} sx={{"display":"flex","gap":"8px"}}>
              <Box component="span" sx={{"mt":"8px","flexShrink":0,"borderRadius":"9999px","backgroundColor":"var(--mui-palette-primary-main)"}} aria-hidden="true" />
              <Box component="span">{action}</Box>
            </Box>
          ))}
        </Box>
      </Box>

      <Box component="dl" sx={{"display":"grid","gridTemplateColumns":"repeat(2, minmax(0, 1fr))","gap":"12px","fontSize":14,"sm":{"gridTemplateColumns":"repeat(4, minmax(0, 1fr))"}}}>
        <Box component="div">
          <Box component="dt" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{t("guidance.targetBand")}</Box>
          <Box component="dd" sx={{"fontWeight":500}}>
            {formatNumber(guidance.thresholds.low, i18n.language)}–{formatNumber(guidance.thresholds.high, i18n.language)}%
          </Box>
        </Box>
        <Box component="div">
          <Box component="dt" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{t("guidance.readingUsed")}</Box>
          <Box component="dd" sx={{"fontWeight":500}}>
            {guidance.inputs.moisture_percentage == null
              ? t("common.noData")
              : `${formatNumber(guidance.inputs.moisture_percentage, i18n.language)}%`}
          </Box>
        </Box>
        <Box component="div">
          <Box component="dt" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{t("fieldDetail.lastReading")}</Box>
          <Box component="dd" sx={{"fontWeight":500}}>
            {guidance.inputs.recorded_at ? ageLabel(t, guidance.inputs.age_hours) : t("freshness.missing")}
          </Box>
        </Box>
        <Box component="div">
          <Box component="dt" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{t("common.sensor")}</Box>
          <Box component="dd" sx={{"fontWeight":500}}>{guidance.inputs.sensor_identifier || t("fields.card.noSensor")}</Box>
        </Box>
      </Box>

      {guidance.inputs.weather && (
        <Box component="p" sx={{"display":"flex","alignItems":"start","gap":"8px","borderRadius":"6px","borderColor":"color-mix(in srgb, var(--mui-palette-info-main) 30%, transparent)","borderWidth":1,"backgroundColor":"color-mix(in srgb, var(--mui-palette-info-main) 5%, transparent)","p":"12px","fontSize":14}}>
          <Info style={{"marginTop":"2px","height":"16px","width":"16px","flexShrink":0,"color":"var(--mui-palette-info-main)"}} aria-hidden="true" />
          <Box component="span">
            {t("guidance.weatherUsed", {
              rain: Math.round(guidance.inputs.weather.rainfall_probability),
              temp: Math.round(guidance.inputs.weather.temperature),
            })}
          </Box>
        </Box>
      )}

      {language !== "en" && guidance.review_required && (
        <Box component="p" sx={{"display":"flex","alignItems":"start","gap":"8px","borderRadius":"6px","borderColor":"color-mix(in srgb, var(--mui-palette-warning-main) 40%, transparent)","borderWidth":1,"backgroundColor":"color-mix(in srgb, var(--mui-palette-warning-main) 10%, transparent)","p":"12px","fontSize":14}}>
          <CircleHelp style={{"marginTop":"2px","height":"16px","width":"16px","flexShrink":0}} aria-hidden="true" />
          <Box component="span">{guidance.review_note}</Box>
        </Box>
      )}

      <Box component="details" sx={{"borderRadius":"6px","borderColor":"var(--mui-palette-divider)","borderWidth":1,"p":"12px"}}>
        <Box component="summary" sx={{"cursor":"pointer","fontSize":14,"fontWeight":500}}>{t("guidance.limitations")}</Box>
        <Box component="ul" sx={{"mt":"8px","& > :not(style) ~ :not(style)":{"marginTop":"4px"},"pl":"20px","fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
          {guidance.limitations.map((item) => (
            <Box component="li" key={item}>{item}</Box>
          ))}
        </Box>
      </Box>
    </Box>
  )
}
