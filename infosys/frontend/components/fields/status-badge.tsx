"use client"
import Box from "@mui/material/Box"
import Chip from "@mui/material/Chip"
import { useTranslation } from "react-i18next"
import { FRESHNESS_TONE, STATUS_DOT, STATUS_TONE, freshnessLabel, statusLabel } from "@/lib/status"

export function StatusBadge({ status }: { status: string; className?: string }) {
  const { t } = useTranslation()
  const tone = STATUS_TONE[status as keyof typeof STATUS_TONE] || STATUS_TONE.no_data
  const dot = STATUS_DOT[status as keyof typeof STATUS_DOT] || STATUS_DOT.no_data
  return <Chip size="small" variant="outlined" label={<Box sx={{ display: "inline-flex", alignItems: "center", gap: 0.75 }}>
    <Box component="span" aria-hidden="true" sx={{ ...dot, width: 7, height: 7, borderRadius: "50%" }} />
    {statusLabel(t, status)}
  </Box>} sx={{ ...tone, borderWidth: 1, fontWeight: 650 }} />
}

export function FreshnessBadge({ freshness }: { freshness: string; className?: string }) {
  const { t } = useTranslation()
  const tone = FRESHNESS_TONE[freshness as keyof typeof FRESHNESS_TONE] || FRESHNESS_TONE.missing
  return <Chip size="small" variant="outlined" label={freshnessLabel(t, freshness)} sx={{ ...tone, borderWidth: 1, fontWeight: 600 }} />
}
