"use client"

import Box from "@mui/material/Box"
import { useCallback, useEffect, useMemo, useState } from "react"
import { useTranslation } from "react-i18next"
import { CalendarRange, Droplets } from "lucide-react"
import { api } from "@/lib/api"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Select, SelectOption } from "@/components/ui/select"
import { Skeleton } from "@/components/ui/skeleton"
import { MoistureTrendChart } from "@/components/analytics/water-charts"
import { formatDateTime } from "@/lib/utils"
import type { FieldSummary, Reading } from "@/lib/types"

type RangeKey = "24h" | "7d" | "30d" | "custom"

const RANGE_DAYS: Record<Exclude<RangeKey, "custom">, number> = {
  "24h": 1,
  "7d": 7,
  "30d": 30,
}

/**
 * Interactive soil moisture trend with a field selector and a time range.
 *
 * Missing readings are returned by the API as gaps and are drawn as gaps:
 * the chart never interpolates a missing measurement.
 */
export function MoistureTrendPanel({ fields, selectedFieldId, onSelectedFieldChange }: { fields: FieldSummary[]; selectedFieldId?: string; onSelectedFieldChange?: (fieldId: string) => void }) {
  const { t, i18n } = useTranslation()
  const [fieldId, setFieldId] = useState<string>("")
  const [range, setRange] = useState<RangeKey>("7d")
  const [customStart, setCustomStart] = useState("")
  const [customEnd, setCustomEnd] = useState("")
  const [readings, setReadings] = useState<Reading[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState("")

  const selected = useMemo(
    () => fields.find((field) => String(field.id) === (selectedFieldId || fieldId)) || fields[0] || null,
    [fields, fieldId, selectedFieldId]
  )

  const load = useCallback(async () => {
    if (!selected) {
      setReadings([])
      return
    }
    setLoading(true)
    setError("")
    try {
      const now = new Date()
      let start = new Date(now)
      if (range === "custom") {
        if (!customStart || !customEnd) {
          setReadings([])
          setLoading(false)
          return
        }
        start = new Date(customStart)
      } else {
        start.setDate(start.getDate() - RANGE_DAYS[range])
      }
      const data = await api.get<Reading[]>(
        `/api/v1/sensors/?field_id=${selected.id}&start_date=${start.toISOString()}&end_date=${now.toISOString()}&limit=500`
      )
      setReadings(data)
    } catch (err: any) {
      setError(err.message || t("errors.networkError"))
      setReadings([])
    } finally {
      setLoading(false)
    }
  }, [selected, range, customStart, customEnd, t])

  useEffect(() => {
    load()
  }, [load])

  const chartData = useMemo(
    () =>
      readings
        .slice()
        .reverse()
        .map((reading) => ({
          time: reading.recorded_at ? formatDateTime(reading.recorded_at, i18n.language) : "",
          moisture: reading.moisture_percentage == null ? null : Number(reading.moisture_percentage),
        })),
    [readings, i18n.language]
  )

  return (
    <Card>
      <CardHeader sx={{"flexDirection":"column","gap":"12px"}}>
        <Box component="div" sx={{"display":"flex","flexWrap":"wrap","alignItems":"center","justifyContent":"space-between","gap":"12px"}}>
          <CardTitle sx={{"fontSize":18}}>{t("analytics.moistureTrends")}</CardTitle>
          <Select
            value={selected ? String(selected.id) : ""}
            onChange={(event) => { setFieldId(event.target.value); onSelectedFieldChange?.(event.target.value) }}
            sx={{"width":"192px"}}
            aria-label={t("analytics.selectField")}
          >
            {fields.map((field) => (
              <SelectOption key={field.id} value={String(field.id)}>
                {field.field_name}
              </SelectOption>
            ))}
          </Select>
        </Box>

        <Box component="div" sx={{"display":"flex","flexWrap":"wrap","alignItems":"center","gap":"8px"}}>
          <Box component="div" sx={{"display":"flex","gap":"4px"}} role="group" aria-label={t("analytics.rangeLabel")}>
            {(["24h", "7d", "30d"] as const).map((value) => (
              <Button
                key={value}
                variant={range === value ? "secondary" : "ghost"}
                size="sm"
                aria-pressed={range === value}
                onClick={() => setRange(value)}
              >
                {t(`fieldDetail.chart.${value === "24h" ? "hours24" : value === "7d" ? "days7" : "days30"}`)}
              </Button>
            ))}
            <Button
              variant={range === "custom" ? "secondary" : "ghost"}
              size="sm"
              aria-pressed={range === "custom"}
              onClick={() => setRange("custom")}
            >
              <CalendarRange style={{"marginRight":"6px","height":"16px","width":"16px"}} aria-hidden="true" />
              {t("analytics.customRange")}
            </Button>
          </Box>

          {range === "custom" && (
            <Box component="div" sx={{"display":"flex","flexWrap":"wrap","alignItems":"end","gap":"8px"}}>
              <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"4px"}}}>
                <Label htmlFor="moisture-start" sx={{"fontSize":12}}>
                  {t("analytics.from")}
                </Label>
                <Input
                  id="moisture-start"
                  type="date"
                  value={customStart}
                  onChange={(event) => setCustomStart(event.target.value)}
                />
              </Box>
              <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"4px"}}}>
                <Label htmlFor="moisture-end" sx={{"fontSize":12}}>
                  {t("analytics.to")}
                </Label>
                <Input
                  id="moisture-end"
                  type="date"
                  value={customEnd}
                  onChange={(event) => setCustomEnd(event.target.value)}
                />
              </Box>
            </Box>
          )}
        </Box>
      </CardHeader>

      <CardContent sx={{"& > :not(style) ~ :not(style)":{"marginTop":"12px"}}}>
        {error && (
          <Box component="div" role="alert" sx={{"borderRadius":"6px","borderColor":"color-mix(in srgb, var(--mui-palette-error-main) 40%, transparent)","borderWidth":1,"backgroundColor":"color-mix(in srgb, var(--mui-palette-error-main) 5%, transparent)","p":"12px","fontSize":14,"color":"var(--mui-palette-error-main)"}}>
            {error}
          </Box>
        )}

        {selected && (
          <Box component="p" sx={{"fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>
            {t("analytics.bandFor")}: {selected.threshold_low ?? "—"}–{selected.threshold_high ?? "—"}% ·{" "}
            {t("analytics.readingsShown")}: {readings.length}
          </Box>
        )}

        {loading ? (
          <Skeleton sx={{"height":"256px","width":"100%"}} />
        ) : (
          <MoistureTrendChart
            data={chartData}
            bandLow={selected?.threshold_low ?? null}
            bandHigh={selected?.threshold_high ?? null}
            label={selected ? t("analytics.moistureTrendFor", { field: selected.field_name }) : undefined}
          />
        )}

        {selected && chartData.length > 0 && (
          <Box component="details" sx={{"borderRadius":"6px","borderColor":"var(--mui-palette-divider)","borderWidth":1,"p":"12px","fontSize":14}}>
            <Box component="summary" sx={{"cursor":"pointer","fontWeight":500}}>
              {t("analytics.showDataTable")}
            </Box>
            <Box component="div" sx={{"mt":"8px","maxHeight":"256px","overflowY":"auto"}}>
              <Box component="table" sx={{"width":"100%","fontSize":12}}>
                <Box component="thead">
                  <Box component="tr" sx={{"borderWidth":1,"borderColor":"var(--mui-palette-divider)"}}>
                    <Box component="th" scope="col" sx={{"py":"4px"}}>{t("readings.history.timestamp")}</Box>
                    <Box component="th" scope="col" sx={{"py":"4px"}}>{t("readings.history.moisture")}</Box>
                    <Box component="th" scope="col" sx={{"py":"4px"}}>{t("common.source")}</Box>
                  </Box>
                </Box>
                <Box component="tbody">
                  {chartData.map((point, index) => (
                    <Box component="tr" key={`${point.time}-${index}`} sx={{"borderWidth":1,"borderColor":"color-mix(in srgb, var(--mui-palette-divider) 40%, transparent)"}}>
                      <Box component="td" sx={{"py":"4px"}}>{point.time}</Box>
                      <Box component="td" sx={{"py":"4px"}}>{point.moisture == null ? "—" : `${point.moisture}%`}</Box>
                      <Box component="td" sx={{"py":"4px"}}>{t("common.source")}</Box>
                    </Box>
                  ))}
                </Box>
              </Box>
            </Box>
          </Box>
        )}

        <Box component="p" sx={{"display":"flex","alignItems":"start","gap":"8px","fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>
          <Droplets style={{"marginTop":"2px","flexShrink":0}} aria-hidden="true" />
          {t("analytics.gapNotice")}
        </Box>
      </CardContent>
    </Card>
  )
}
