"use client"

import Box from "@mui/material/Box"
import { useEffect, useState } from "react"
import { useRouter, usePathname } from "next/navigation"
import { AppSidebar } from "@/components/layout/sidebar"
import { TopBar } from "@/components/layout/top-bar"

export default function ProtectedLayout({
  children,
}: {
  children: React.ReactNode
}) {
  const router = useRouter()
  const pathname = usePathname()
  const [mounted, setMounted] = useState(false)

  useEffect(() => {
    setMounted(true)
  }, [router])

  if (!mounted) return null

  return (
    <Box component="div" sx={{"position":"relative"}}>
      <AppSidebar />
      <Box component="div" sx={{"md":{"pl":"256px"},"minHeight":"100vh"}}>
        <TopBar />
        <Box component="main" sx={{"pt":"24px","pb":"40px","px":"24px"}}>{children}</Box>
      </Box>
    </Box>
  )
}
