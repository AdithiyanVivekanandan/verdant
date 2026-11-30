"use client"
import Box from "@mui/material/Box"
import type { ReactNode } from "react"

export function PageContainer({ children }: { className?: string; children: ReactNode }) {
  return <Box component="main" id="main" sx={{ width: "100%", maxWidth: 1440, mx: "auto", flex: 1, minWidth: 0, px: { xs: 2, sm: 3, lg: 4 }, pt: { xs: 2.25, md: 3.5 }, pb: { xs: 12, md: 5 } }}>{children}</Box>
}
export function PageHeader({ title, description, action }: { title: string; description?: string; action?: ReactNode }) {
  return <Box sx={{ display: "flex", flexDirection: { xs: "column", lg: "row" }, alignItems: { lg: "center" }, justifyContent: "space-between", gap: 2, mb: 4 }}>
    <Box>
      <Box component="h1" sx={{ fontSize: "1.5rem", lineHeight: 1.35, fontWeight: 700 }}>{title}</Box>
      {description && <Box component="p" sx={{ color: "text.secondary", fontSize: "0.875rem", mt: 0.5 }}>{description}</Box>}
    </Box>
    {action && <Box sx={{ display: "flex", alignItems: "center", gap: 1 }}>{action}</Box>}
  </Box>
}
