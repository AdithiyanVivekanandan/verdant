"use client"
import Box from "@mui/material/Box"
import { Globe } from "lucide-react"
import { useTranslation } from "react-i18next"
import { useLanguage } from "@/components/layout/i18n-provider"
import { LANGUAGE_NAMES } from "@/lib/i18n"
import type { Language } from "@/lib/i18n"
const LANGUAGES: Language[] = ["en", "hi", "kn", "ta"]
export function LanguageSelect({ compact = false, sx }: { compact?: boolean; sx?: Record<string, any> }) {
  const { t } = useTranslation()
  const { language, setLanguage } = useLanguage()
  return <Box component="label" sx={{ display: "inline-flex", alignItems: "center", gap: 1, border: 1, borderColor: "divider", bgcolor: "background.paper", borderRadius: 1.5, px: 1.25, py: 0.75, fontSize: 14, ...sx }}>
    <Globe style={{ width: 16, height: 16, color: "var(--mui-palette-text-secondary)" }} aria-hidden="true" />
    <Box component="span" sx={compact ? { position: "absolute", width: 1, height: 1, p: 0, m: -1, overflow: "hidden", clip: "rect(0,0,0,0)", whiteSpace: "nowrap", border: 0 } : undefined}>{t("common.language")}</Box>
    <Box component="select" value={language} onChange={(event) => setLanguage(event.target.value as Language)} aria-label={t("common.language")} sx={{ maxWidth: "8.5rem", cursor: "pointer", bgcolor: "transparent", fontSize: 14, border: 0, minHeight: 32, "&:focus-visible": { outline: "2px solid", outlineColor: "primary.main" } }}>
      {LANGUAGES.map((code) => <Box component="option" key={code} value={code}>{LANGUAGE_NAMES[code]}</Box>)}
    </Box>
  </Box>
}
