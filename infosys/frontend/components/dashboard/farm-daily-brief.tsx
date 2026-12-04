"use client"

import Box from "@mui/material/Box"
import { AlertTriangle, CheckCircle2, CloudRain, Clock, RefreshCw, Sparkles, Sprout, WifiOff } from "lucide-react"
import Link from "@/components/ui/link"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Badge } from "@/components/ui/badge"

export interface DailyBriefPayload {
  title: string
  language: string
  generated_at: string
  headline: string
  summary_line: string
  farm_overview: {
    total_fields: number
    fields_requiring_attention: number
    healthy_fields: number
    stale_or_missing_fields: number
    overall_condition: string
  }
  priority_actions: Array<{
    field_id: number
    field_name: string
    crop_type: string
    urgency: string
    status_code: string
    main_issue: string
    why_it_matters: string
    recommended_next_step: string
    evidence_freshness: string
    confidence: string
    action_href: string
  }>
  fields: Array<{
    field_id: number
    field_name: string
    crop_type: string
    growth_stage: string
    status_code: string
    decision_label: string
    current_moisture_pct: number | null
    target_low_pct: number
    target_high_pct: number
    evidence_freshness: string
    recommended_litres: number
    summary_points: string[]
  }>
  weather_impact: {
    fields_with_expected_rain: number
    unavailable_forecast_fields: number
    headline: string
  }
  what_changed: Array<{
    field_id: number
    field_name: string
    description: string
    occurred_at: string
  }>
  resolved_alerts: Array<{
    field_id: number | null
    title: string
    description: string
    occurred_at: string
  }>
}

function statusVariant(code: string): "healthy" | "caution" | "destructive" | "default" {
  if (code === "critical") return "destructive"
  if (code === "attention" || code === "attention_excess" || code === "stale_sensor" || code === "missing_data") return "caution"
  if (code === "healthy" || code === "watch_rain") return "healthy"
  return "default"
}

export function FarmDailyBrief({
  brief,
  isCached = false,
  cachedAt,
  pendingSyncCount = 0,
}: {
  brief: DailyBriefPayload
  isCached?: boolean
  cachedAt?: string | null
  pendingSyncCount?: number
}) {
  const { farm_overview: ov } = brief

  return (
    <Box sx={{ display: "flex", flexDirection: "column", gap: 2.5 }}>
      {/* A. Farm Overview Header */}
      <Card>
        <CardContent className="p-5 sm:p-6">
          <Box sx={{ display: "flex", flexWrap: "wrap", alignItems: "flex-start", justifyContent: "space-between", gap: 1.5 }}>
            <Box>
              <Box sx={{ display: "flex", alignItems: "center", gap: 1, mb: 0.75 }}>
                <Sprout size={18} className="text-[#386B55]" aria-hidden="true" />
                <Box component="span" sx={{ fontSize: "0.8125rem", fontWeight: 600, color: "primary.main", letterSpacing: "0.02em" }}>
                  {brief.title}
                </Box>
                {isCached && (
                  <Badge variant="caution" className="inline-flex items-center gap-1">
                    <WifiOff size={12} aria-hidden="true" />
                    Cached
                  </Badge>
                )}
                {pendingSyncCount > 0 && (
                  <Badge variant="caution" className="inline-flex items-center gap-1">
                    <RefreshCw size={12} aria-hidden="true" />
                    {pendingSyncCount} pending sync
                  </Badge>
                )}
              </Box>
              <Box component="h1" sx={{ fontSize: { xs: "1.35rem", md: "1.65rem" }, fontWeight: 700, mb: 0.5 }}>
                {brief.headline}
              </Box>
              <Box component="p" sx={{ fontSize: "0.9375rem", color: "text.secondary" }}>
                {brief.summary_line}
              </Box>
            </Box>

            <Box sx={{ display: "flex", alignItems: "center", gap: 0.75, fontSize: "0.8125rem", color: "text.secondary" }}>
              <Clock size={14} aria-hidden="true" />
              <span>
                Updated {new Date(cachedAt || brief.generated_at).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}
              </span>
            </Box>
          </Box>

          {/* 4-tile Farm Overview KPIs */}
          <Box sx={{ display: "grid", gridTemplateColumns: { xs: "repeat(2, 1fr)", sm: "repeat(4, 1fr)" }, gap: 1.5, mt: 2.5 }}>
            <Box sx={{ p: 1.5, borderRadius: 2, bgcolor: "background.default", border: 1, borderColor: "divider" }}>
              <Box sx={{ fontSize: "0.75rem", color: "text.secondary" }}>Registered fields</Box>
              <Box sx={{ fontSize: "1.375rem", fontWeight: 700, mt: 0.25 }}>{ov.total_fields}</Box>
            </Box>
            <Box sx={{ p: 1.5, borderRadius: 2, bgcolor: ov.fields_requiring_attention > 0 ? "#FDF0F0" : "background.default", border: 1, borderColor: "divider" }}>
              <Box sx={{ fontSize: "0.75rem", color: "text.secondary" }}>Need attention</Box>
              <Box sx={{ fontSize: "1.375rem", fontWeight: 700, mt: 0.25, color: ov.fields_requiring_attention > 0 ? "#C65B4E" : "text.primary" }}>
                {ov.fields_requiring_attention}
              </Box>
            </Box>
            <Box sx={{ p: 1.5, borderRadius: 2, bgcolor: "#E3F0E8", border: 1, borderColor: "divider" }}>
              <Box sx={{ fontSize: "0.75rem", color: "text.secondary" }}>Healthy</Box>
              <Box sx={{ fontSize: "1.375rem", fontWeight: 700, mt: 0.25, color: "#294F40" }}>{ov.healthy_fields}</Box>
            </Box>
            <Box sx={{ p: 1.5, borderRadius: 2, bgcolor: "background.default", border: 1, borderColor: "divider" }}>
              <Box sx={{ fontSize: "0.75rem", color: "text.secondary" }}>Sensor checks</Box>
              <Box sx={{ fontSize: "1.375rem", fontWeight: 700, mt: 0.25 }}>{ov.stale_or_missing_fields}</Box>
            </Box>
          </Box>
        </CardContent>
      </Card>

      {/* B. Priority Actions */}
      {brief.priority_actions.length > 0 && (
        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="flex items-center gap-2 text-base font-semibold">
              <AlertTriangle size={18} className="text-[#A66F24]" aria-hidden="true" />
              Priority Actions Today
            </CardTitle>
          </CardHeader>
          <CardContent className="space-y-3">
            {brief.priority_actions.map((act) => (
              <Box
                key={act.field_id}
                sx={{
                  p: 2,
                  borderRadius: 2,
                  border: 1,
                  borderColor: "divider",
                  bgcolor: "background.default",
                  display: "flex",
                  flexDirection: { xs: "column", sm: "row" },
                  justifyContent: "space-between",
                  gap: 1.5,
                }}
              >
                <Box sx={{ spaceY: 0.5 }}>
                  <Box sx={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: 1, mb: 0.5 }}>
                    <Box component="span" sx={{ fontWeight: 700, fontSize: "1rem" }}>{act.field_name}</Box>
                    <Badge variant={statusVariant(act.status_code)}>{act.crop_type}</Badge>
                    <Box component="span" sx={{ fontSize: "0.75rem", color: "text.secondary" }}>
                      Evidence: {act.evidence_freshness} · Confidence: {act.confidence}
                    </Box>
                  </Box>
                  <Box sx={{ fontWeight: 600, fontSize: "0.9375rem", mb: 0.25 }}>{act.main_issue}</Box>
                  <Box sx={{ fontSize: "0.875rem", color: "text.secondary" }}>{act.why_it_matters}</Box>
                  <Box sx={{ fontSize: "0.875rem", color: "primary.dark", fontWeight: 500, mt: 0.5 }}>
                    Next: {act.recommended_next_step}
                  </Box>
                </Box>
                <Box sx={{ display: "flex", alignItems: "center", flexShrink: 0 }}>
                  <Link
                    href={act.action_href}
                    sx={{
                      display: "inline-flex",
                      minHeight: 44,
                      alignItems: "center",
                      justifyContent: "center",
                      borderRadius: 2,
                      bgcolor: "#386B55",
                      px: 2,
                      fontSize: "0.875rem",
                      fontWeight: 600,
                      color: "#FFFFFF",
                      textDecoration: "none",
                      "&:hover": { bgcolor: "#294F40" },
                    }}
                  >
                    Open Field
                  </Link>
                </Box>
              </Box>
            ))}
          </CardContent>
        </Card>
      )}

      {/* C. Field-by-Field Summaries (Every Field) */}
      {brief.fields.length > 0 && (
        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="text-base font-semibold">Field-by-Field Summary</CardTitle>
          </CardHeader>
          <CardContent>
            <Box sx={{ display: "grid", gridTemplateColumns: { xs: "1fr", md: "repeat(2, 1fr)" }, gap: 2 }}>
              {brief.fields.map((f) => (
                <Box key={f.field_id} sx={{ p: 2, borderRadius: 2, border: 1, borderColor: "divider", bgcolor: "background.paper" }}>
                  <Box sx={{ display: "flex", alignItems: "center", justifyContent: "space-between", mb: 1 }}>
                    <Link href={`/fields/${f.field_id}`} sx={{ fontWeight: 600, fontSize: "1rem", color: "text.primary", textDecoration: "none", "&:hover": { textDecoration: "underline" } }}>
                      {f.field_name}
                    </Link>
                    <Badge variant={statusVariant(f.status_code)}>{f.status_code.replace("_", " ")}</Badge>
                  </Box>
                  <Box sx={{ fontSize: "0.8125rem", color: "text.secondary", mb: 1 }}>
                    {f.crop_type} · {f.growth_stage}
                    {f.current_moisture_pct !== null ? ` · ${f.current_moisture_pct}% moisture` : ""}
                  </Box>
                  <Box component="ol" sx={{ pl: 2.2, m: 0, display: "flex", flexDirection: "column", gap: 0.5, fontSize: "0.875rem" }}>
                    {f.summary_points.map((pt, i) => (
                      <li key={i}>{pt}</li>
                    ))}
                  </Box>
                </Box>
              ))}
            </Box>
          </CardContent>
        </Card>
      )}

      {/* D & E. Weather Impact & What Changed / Resolved */}
      <Box sx={{ display: "grid", gridTemplateColumns: { xs: "1fr", md: "repeat(2, 1fr)" }, gap: 2 }}>
        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="flex items-center gap-2 text-base font-semibold">
              <CloudRain size={18} className="text-[#5485B4]" aria-hidden="true" />
              Weather Impact
            </CardTitle>
          </CardHeader>
          <CardContent>
            <Box sx={{ fontSize: "0.9375rem", color: "text.primary" }}>{brief.weather_impact.headline}</Box>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="flex items-center gap-2 text-base font-semibold">
              <Sparkles size={18} className="text-[#386B55]" aria-hidden="true" />
              What Changed
            </CardTitle>
          </CardHeader>
          <CardContent className="space-y-2">
            {brief.what_changed.length === 0 && brief.resolved_alerts.length === 0 ? (
              <Box sx={{ fontSize: "0.875rem", color: "text.secondary" }}>
                No major moisture shifts or alert transitions since your last check.
              </Box>
            ) : (
              <>
                {brief.resolved_alerts.map((ra, idx) => (
                  <Box key={`res-${idx}`} sx={{ display: "flex", alignItems: "center", gap: 1, fontSize: "0.875rem", color: "#294F40" }}>
                    <CheckCircle2 size={15} aria-hidden="true" />
                    <span>{ra.title} — {ra.description}</span>
                  </Box>
                ))}
                {brief.what_changed.map((ch, idx) => (
                  <Box key={`chg-${idx}`} sx={{ fontSize: "0.875rem", color: "text.primary" }}>
                    • {ch.description}
                  </Box>
                ))}
              </>
            )}
          </CardContent>
        </Card>
      </Box>
    </Box>
  )
}
