"use client"
import { useMemo } from "react"
import { usePathname, useRouter } from "next/navigation"
import { useTranslation } from "react-i18next"
import Box from "@mui/material/Box"
import Drawer from "@mui/material/Drawer"
import { LogOut, LayoutDashboard, Map, Plus, Activity, Sun, Settings, ChevronLeft, Sprout, FileText, CircleHelp, MessageSquare } from "lucide-react"
import { useLanguage } from "@/components/layout/i18n-provider"
import { LanguageSelect } from "@/components/layout/language-select"
import { createBrowserSupabaseClient } from "@/lib/supabase/client"
import { clearUserOfflineData } from "@/lib/offline-queue"

const navItems = [
  { href: "/dashboard", icon: LayoutDashboard, labelKey: "nav.dashboard" },
  { href: "/fields", icon: Map, labelKey: "nav.myFields" },
  { href: "/weather", icon: Sun, labelKey: "nav.weather" },
  { href: "/chat", icon: MessageSquare, labelKey: "nav.askVerdant" },
  { href: "/readings", icon: Activity, labelKey: "nav.sensorReadings" },
  { href: "/guidance", icon: Sprout, labelKey: "nav.guidance" },
  { href: "/reports", icon: FileText, labelKey: "nav.reports" },
]
const bottomItems = [
  { href: "/settings", icon: Settings, labelKey: "nav.settings" },
  { href: "/settings/diagnostics", icon: Activity, labelKey: "settings.diagnostics" },
  { href: "/help", icon: CircleHelp, labelKey: "nav.help" },
]
function isItemActive(pathname: string, href: string) {
  if (href === "/fields") return pathname === "/fields" || /^\/fields\/\d+/.test(pathname)
  if (href === "/settings") return pathname === href
  return pathname === href || pathname.startsWith(`${href}/`)
}

export function AppSidebar({ collapsed = false, onToggle }: { collapsed?: boolean; onToggle?: () => void }) {
  const { t } = useTranslation()
  const { language } = useLanguage()
  const router = useRouter()
  const supabase = useMemo(() => createBrowserSupabaseClient(), [])
  const pathname = usePathname()
  const handleSignOut = async () => { await clearUserOfflineData(); await supabase.auth.signOut(); router.push("/auth/login") }
  const renderItem = (item: { href: string; icon: typeof LayoutDashboard; labelKey: string }) => {
    const Icon = item.icon
    const active = isItemActive(pathname, item.href)
    return <Box key={item.href} component="button" type="button" onClick={() => router.push(item.href)} aria-label={collapsed ? t(item.labelKey) : undefined} aria-current={active ? "page" : undefined} title={collapsed ? t(item.labelKey) : undefined} sx={{ display: "flex", alignItems: "center", justifyContent: collapsed ? "center" : "flex-start", gap: 1.5, width: "100%", minHeight: 44, px: collapsed ? 1 : 1.5, py: 1, border: 0, borderRadius: 1, color: active ? "primary.dark" : "text.secondary", bgcolor: active ? "action.selected" : "transparent", fontSize: 14, fontWeight: active ? 650 : 500, cursor: "pointer", textAlign: "left", transition: "background-color 160ms ease, color 160ms ease", "&:hover": { bgcolor: "action.hover", color: "text.primary" }, "&:focus-visible": { outline: "3px solid", outlineColor: "primary.main", outlineOffset: 2 } }}>
      <Icon style={{ width: 20, height: 20, flexShrink: 0 }} aria-hidden="true" />
      {!collapsed && <Box component="span" sx={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>{t(item.labelKey)}</Box>}
    </Box>
  }
  return <Drawer variant="permanent" sx={{ width: collapsed ? 76 : 248, flexShrink: 0, display: { xs: "none", md: "block" }, "& .MuiDrawer-paper": { boxSizing: "border-box", width: collapsed ? 76 : 248, height: "100dvh", position: "sticky", top: 0, border: 0, borderRight: 1, borderColor: "divider", bgcolor: "background.paper", transition: "width 180ms ease" } }}>
    <Box component="aside" aria-label={t("nav.mainNavigation")} sx={{ display: "flex", flexDirection: "column", height: "100%" }}>
    <Box sx={{ display: "flex", alignItems: "center", justifyContent: collapsed ? "center" : "space-between", gap: 1, px: 1.5, py: 2.5 }}>
      <Box sx={{ display: "flex", alignItems: "center", gap: 1, minWidth: 0 }}>
        <Box sx={{ display: "grid", width: 36, height: 36, flexShrink: 0, placeItems: "center", borderRadius: 2, bgcolor: "primary.main", color: "primary.contrastText" }}><LeafMark /></Box>
        {!collapsed && <Box component="span" sx={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap", fontSize: 14, fontWeight: 700 }}>{t("common.appName")}</Box>}
      </Box>
      {!collapsed && <Box component="button" type="button" onClick={onToggle} aria-label={t("nav.collapseSidebar")} sx={{ display: "grid", placeItems: "center", width: 44, height: 44, border: 0, borderRadius: 1, color: "text.secondary", bgcolor: "transparent", cursor: "pointer", "&:hover": { bgcolor: "action.hover" } }}><ChevronLeft size={16} /></Box>}
    </Box>
    {collapsed && <Box component="button" type="button" onClick={onToggle} aria-label={t("nav.expandSidebar")} sx={{ display: "grid", placeItems: "center", width: 44, height: 44, mx: "auto", mb: 1, border: 0, borderRadius: 2, color: "text.secondary", bgcolor: "transparent", cursor: "pointer", "&:hover": { bgcolor: "action.hover" } }}><ChevronLeft size={16} style={{ transform: "rotate(180deg)" }} /></Box>}
    <Box component="nav" aria-label={t("nav.mainNavigation")} sx={{ flex: 1, overflowY: "auto", px: 1, "& > :not(style) ~ :not(style)": { mt: 0.5 } }}>
      {navItems.map(renderItem)}
      <Box sx={{ pt: 1 }}>{renderItem({ href: "/fields/new", icon: Plus, labelKey: "nav.registerField" })}</Box>
    </Box>
    <Box sx={{ borderTop: 1, borderColor: "divider", px: 1.5, pb: 3, pt: 2 }}>
      <Box sx={{ "& > :not(style) ~ :not(style)": { mt: 0.5 } }}>
        {bottomItems.map(renderItem)}
        {!collapsed && <Box sx={{ pt: 1 }}><LanguageSelect sx={{ width: "100%" }} compact /></Box>}
        {collapsed && <Box component="p" lang={language} sx={{ py: 0.5, textAlign: "center", fontSize: 10, fontWeight: 600, textTransform: "uppercase", color: "text.secondary" }}>{language}</Box>}
        <Box component="button" type="button" onClick={handleSignOut} aria-label={collapsed ? t("common.logout") : undefined} title={collapsed ? t("common.logout") : undefined} sx={{ display: "flex", alignItems: "center", justifyContent: collapsed ? "center" : "flex-start", gap: 1.5, width: "100%", minHeight: 44, px: collapsed ? 1 : 1.5, py: 1, border: 0, borderRadius: 1, color: "text.secondary", bgcolor: "transparent", fontSize: 14, fontWeight: 500, cursor: "pointer", "&:hover": { bgcolor: "action.hover", color: "text.primary" } }}>
          <LogOut size={20} />{!collapsed && <Box component="span">{t("common.logout")}</Box>}
        </Box>
      </Box>
    </Box>
    </Box>
  </Drawer>
}
function LeafMark() {
  return <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" width="20" height="20" aria-hidden="true"><path d="M11 20A7 7 0 0 1 9.8 6.1C15.5 5 17 4.48 19 2c1 2 2 4.18 2 8 0 5.5-4.78 10-10 10Z" /><path d="M2 21c0-3 1.85-5.36 5.08-6" /></svg>
}
