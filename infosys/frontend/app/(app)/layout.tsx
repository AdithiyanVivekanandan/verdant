"use client"

import Box from "@mui/material/Box"
import { useEffect, useState } from "react"
import { useTranslation } from "react-i18next"
import { AppSidebar } from "@/components/layout/sidebar"
import { MobileNavigation } from "@/components/layout/mobile-navigation"
import { TopBar } from "@/components/layout/top-bar"
import { PageContainer } from "@/components/layout/page-container"
import { OfflineBanner } from "@/components/layout/offline-banner"

export default function AppLayout({
  children,
}: {
  children: React.ReactNode
}) {
  const { t } = useTranslation()
  const [sidebarCollapsed, setSidebarCollapsed] = useState(true)
  const [showMoreSheet, setShowMoreSheet] = useState(false)

  useEffect(() => {
    const syncSidebar = () => setSidebarCollapsed(window.innerWidth < 1280)
    syncSidebar()
    window.addEventListener("resize", syncSidebar)
    return () => window.removeEventListener("resize", syncSidebar)
  }, [])

  return (
    <Box component="div" sx={{"display":"flex","minHeight":"100vh","backgroundColor":"var(--mui-palette-background-default)"}}>
      <Box component="a"
        href="#main"
        sx={{"position":"absolute","width":1,"height":1,"padding":0,"margin":-1,"overflow":"hidden","clip":"rect(0, 0, 0, 0)","whiteSpace":"nowrap","border":0,"&:focus-visible":{"position":"fixed","width":"auto","height":"auto","padding":0,"margin":0,"overflow":"visible","clip":"auto","whiteSpace":"normal","left":16,"top":16,"zIndex":50,"borderRadius":"6px","backgroundColor":"var(--mui-palette-primary-main)","px":"16px","py":"8px","color":"var(--mui-palette-primary-contrastText)"}}}
      >
        {t("common.skipToContent")}
      </Box>
      <AppSidebar
        collapsed={sidebarCollapsed}
        onToggle={() => setSidebarCollapsed((prev) => !prev)}
      />
      <Box component="div" sx={{"display":"flex","minWidth":"0px","flex":"1","flexDirection":"column"}}>
        <TopBar />
        <OfflineBanner />
        <PageContainer>{children}</PageContainer>
      </Box>
      <MobileNavigation
        showMoreSheet={showMoreSheet}
        toggleMoreSheet={() => setShowMoreSheet((prev) => !prev)}
      />
    </Box>
  )
}
