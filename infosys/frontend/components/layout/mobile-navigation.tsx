"use client"

import BottomNavigation from "@mui/material/BottomNavigation"
import BottomNavigationAction from "@mui/material/BottomNavigationAction"
import Box from "@mui/material/Box"
import Drawer from "@mui/material/Drawer"
import { useMemo } from "react"
import { usePathname, useRouter } from "next/navigation"
import { useTranslation } from "react-i18next"
import { LayoutDashboard, Map, Activity, MoreHorizontal, Settings, Sun, Plus, Sprout, FileText, CircleHelp, LogOut, MessageSquare } from "lucide-react"
import { LanguageSelect } from "@/components/layout/language-select"
import { createBrowserSupabaseClient } from "@/lib/supabase/client"
import { clearUserOfflineData } from "@/lib/offline-queue"
import Link from "@/components/ui/link"

const primaryItems = [
  { href: "/dashboard", icon: LayoutDashboard, labelKey: "nav.home" },
  { href: "/fields", icon: Map, labelKey: "nav.myFields" },
  { href: "/weather", icon: Sun, labelKey: "nav.weather" },
  { href: "/chat", icon: MessageSquare, labelKey: "nav.askVerdant", fallbackLabel: "Ask Verdant" },
]
const sheetItems = [
  { href: "/readings", icon: Activity, labelKey: "nav.sensorReadings" },
  { href: "/guidance", icon: Sprout, labelKey: "nav.guidance" },
  { href: "/fields/new", icon: Plus, labelKey: "nav.registerField" },
  { href: "/reports", icon: FileText, labelKey: "nav.reports" },
  { href: "/help", icon: CircleHelp, labelKey: "nav.help" },
  { href: "/settings", icon: Settings, labelKey: "nav.settings" },
  { href: "/settings/diagnostics", icon: Activity, labelKey: "settings.diagnostics" },
]
function isActive(pathname: string, href: string) {
  if (href === "/fields") return pathname === "/fields" || /^\/fields\/\d+/.test(pathname)
  if (href === "/settings") return pathname === href
  return pathname === href || pathname.startsWith(`${href}/`)
}

export function MobileNavigation({ showMoreSheet, toggleMoreSheet }: { showMoreSheet: boolean; toggleMoreSheet: () => void }) {
  const { t } = useTranslation()
  const pathname = usePathname()
  const router = useRouter()
  const supabase = useMemo(() => createBrowserSupabaseClient(), [])
  const signOut = async () => { toggleMoreSheet(); await clearUserOfflineData(); await supabase.auth.signOut(); router.push("/auth/login") }
  const selectedValue = primaryItems.find((item) => isActive(pathname, item.href))?.href || (showMoreSheet ? "more" : false)

  return <>
    <BottomNavigation
      component="nav"
      aria-label={t("nav.mainNavigation")}
      value={selectedValue}
      onChange={(_, value) => value === "more" ? toggleMoreSheet() : router.push(value)}
      showLabels
      sx={{ position: "fixed", insetInline: 0, bottom: 0, zIndex: 40, display: { xs: "flex", md: "none" }, height: "calc(64px + env(safe-area-inset-bottom))", pb: "env(safe-area-inset-bottom)", borderTop: 1, borderColor: "divider", bgcolor: "background.paper", boxShadow: "0 -3px 16px rgba(37,43,41,.06)" }}
    >
      {primaryItems.map(({ href, icon: Icon, labelKey, fallbackLabel }) => <BottomNavigationAction key={href} value={href} label={t(labelKey) === labelKey && fallbackLabel ? fallbackLabel : t(labelKey)} icon={<Icon size={20} aria-hidden="true" />} />)}
      <BottomNavigationAction value="more" label={t("nav.more")} icon={<MoreHorizontal size={20} aria-hidden="true" />} />
    </BottomNavigation>

    <Drawer
      anchor="bottom"
      open={showMoreSheet}
      onClose={toggleMoreSheet}
      sx={{ display: { xs: "block", md: "none" }, "& .MuiDrawer-paper": { border: 1, borderColor: "divider", borderBottom: 0, borderRadius: "18px 18px 0 0", bgcolor: "background.paper", pb: "env(safe-area-inset-bottom)" } }}
      slotProps={{ paper: { id: "mobile-more-sheet", "aria-label": t("nav.more") } }}
    >
      <Box sx={{ width: "100%", maxWidth: 620, mx: "auto", p: 2 }}>
        <Box sx={{ mb: 1.5, display: "flex", alignItems: "center", justifyContent: "space-between" }}>
          <Box component="h2" sx={{ fontSize: 16, fontWeight: 650 }}>{t("nav.more")}</Box>
          <Box component="button" type="button" onClick={toggleMoreSheet} sx={{ minHeight: 44, px: 1.5, border: 0, borderRadius: 1.5, fontSize: 14, color: "text.secondary", bgcolor: "transparent", cursor: "pointer", "&:hover": { color: "text.primary", bgcolor: "action.hover" } }}>{t("common.close")}</Box>
        </Box>
        <Box sx={{ display: "grid", gridTemplateColumns: { xs: "1fr", sm: "repeat(2, minmax(0, 1fr))" }, gap: 0.5 }}>
          {sheetItems.map(({ href, icon: Icon, labelKey }) => {
            const active = isActive(pathname, href)
            return <Link key={href} href={href} onClick={toggleMoreSheet} aria-current={active ? "page" : undefined} sx={{ display: "flex", alignItems: "center", gap: 1.5, minHeight: 48, px: 1.5, borderRadius: 1.5, color: active ? "primary.dark" : "text.primary", bgcolor: active ? "action.selected" : "transparent", fontSize: 14, fontWeight: active ? 650 : 500, textDecoration: "none", "&:hover": { bgcolor: "action.hover" } }}>
              <Icon size={18} aria-hidden="true" />{t(labelKey)}
            </Link>
          })}
        </Box>
        <Box sx={{ pt: 1.5 }}><LanguageSelect sx={{ width: "100%" }} /></Box>
        <Box component="button" type="button" onClick={signOut} sx={{ mt: 1, display: "flex", alignItems: "center", gap: 1.5, width: "100%", minHeight: 48, px: 1.5, border: 0, borderRadius: 1.5, bgcolor: "transparent", color: "text.primary", fontSize: 14, fontWeight: 500, cursor: "pointer", "&:hover": { bgcolor: "action.hover" } }}>
          <LogOut size={18} aria-hidden="true" />{t("common.logout")}
        </Box>
      </Box>
    </Drawer>
  </>
}
