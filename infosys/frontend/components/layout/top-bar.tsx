"use client"

import Box from "@mui/material/Box"
import { useEffect, useState } from "react"
import Link from "@/components/ui/link"
import { useTranslation } from "react-i18next"
import { Sun, Moon, UserRound } from "lucide-react"
import { Button } from "@/components/ui/button"
import { LanguageSelect } from "@/components/layout/language-select"
import { api } from "@/lib/api"
import type { Profile } from "@/lib/types"

export function TopBar({ pageTitle, breadcrumb }: { pageTitle?: string; breadcrumb?: string }) {
  const { t } = useTranslation()
  const [isDark, setIsDark] = useState(false)
  const [profile, setProfile] = useState<Profile | null>(null)

  useEffect(() => {
    setIsDark(document.documentElement.classList.contains("dark"))
    api.get<Profile>("/api/v1/auth/me").then(setProfile).catch(() => setProfile(null))
  }, [])

  const toggleTheme = () => {
    const next = !document.documentElement.classList.contains("dark")
    document.documentElement.classList.toggle("dark", next)
    try {
      localStorage.setItem("theme", next ? "dark" : "light")
    } catch {
      /* storage can be unavailable */
    }
    setIsDark(next)
  }

  const initial = profile?.full_name?.trim()?.charAt(0)?.toUpperCase()

  return (
    <Box component="header" sx={{"position":"sticky","top":0,"zIndex":30,"display":"flex","height":"64px","flexShrink":0,"alignItems":"center","justifyContent":"space-between","gap":"12px","borderBottom":1,"borderColor":"var(--mui-palette-divider)","backgroundColor":"var(--mui-palette-background-default)","px":"16px","sm":{"px":"24px"},"lg":{"px":"32px"}}}>
      <Box component="div" sx={{"display":"flex","minWidth":"0px","alignItems":"center","gap":"12px"}}>
        <Box component="div" sx={{"display":"flex","height":"32px","width":"32px","flexShrink":0,"alignItems":"center","justifyContent":"center","borderRadius":"6px","backgroundColor":"var(--mui-palette-primary-main)","lg":{"display":"none"}}}>
          <LeafMark style={{"height":"16px","width":"16px","color":"var(--mui-palette-primary-contrastText)"}} />
        </Box>
        <Box component="div" sx={{"minWidth":"0px"}}>
          {pageTitle ? (
            <Box component="h2" sx={{"overflow":"hidden","textOverflow":"ellipsis","whiteSpace":"nowrap","fontSize":14,"fontWeight":600}}>{pageTitle}</Box>
          ) : (
            <Box component="span" sx={{"overflow":"hidden","textOverflow":"ellipsis","whiteSpace":"nowrap","fontSize":14,"fontWeight":600,"lg":{"display":"none"}}}>{t("common.appName")}</Box>
          )}
          {breadcrumb && <Box component="span" sx={{"display":"block","overflow":"hidden","textOverflow":"ellipsis","whiteSpace":"nowrap","fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{breadcrumb}</Box>}
        </Box>
      </Box>

      <Box component="div" sx={{"display":"flex","alignItems":"center","gap":"6px","sm":{"gap":"8px"}}}>
        <LanguageSelect compact sx={{"display":"none","sm":{"display":"inline-flex"}}} />
        <Button
          variant="ghost"
          size="icon"
          sx={{"borderRadius":"9999px"}}
          onClick={toggleTheme}
          aria-label={t("common.theme")}
          aria-pressed={isDark}
        >
          {isDark ? <Moon style={{"height":"16px","width":"16px"}} aria-hidden="true" /> : <Sun style={{"height":"16px","width":"16px"}} aria-hidden="true" />}
        </Button>
        <Link
          href="/settings"
          sx={{"display":"flex","height":"36px","alignItems":"center","gap":"8px","borderRadius":"9999px","borderColor":"var(--mui-palette-divider)","borderWidth":1,"px":"10px","fontSize":14}}
          aria-label={t("nav.accountSettings")}
        >
          <Box component="span" sx={{"display":"flex","height":"24px","width":"24px","alignItems":"center","justifyContent":"center","borderRadius":"9999px","backgroundColor":"var(--mui-palette-secondary-main)","fontSize":12,"fontWeight":600}}>
            {initial || <UserRound style={{}} aria-hidden="true" />}
          </Box>
          <Box component="span" sx={{"display":"none","maxWidth":"10rem","overflow":"hidden","textOverflow":"ellipsis","whiteSpace":"nowrap","sm":{"display":"inline"}}}>
            {profile?.full_name || t("nav.account")}
          </Box>
        </Link>
      </Box>
    </Box>
  )
}

function LeafMark({ style }: { style?: React.CSSProperties }) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      style={style}
      aria-hidden="true"
    >
      <path d="M11 20A7 7 0 0 1 9.8 6.1C15.5 5 17 4.48 19 2c1 2 2 4.18 2 8 0 5.5-4.78 10-10 10Z" />
      <path d="M2 21c0-3 1.85-5.36 5.08-6" />
    </svg>
  )
}
