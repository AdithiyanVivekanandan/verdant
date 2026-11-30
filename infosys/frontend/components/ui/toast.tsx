"use client"
import Box from "@mui/material/Box"
import Typography from "@mui/material/Typography"
import type { ReactNode } from "react"
export function Toast({ variant = "default", children, ...props }: { variant?: "default" | "destructive" | "healthy" | "info"; children: ReactNode } & React.HTMLAttributes<HTMLDivElement>) {
  const tone = variant === "destructive" ? { bgcolor: "error.light", color: "error.dark", borderColor: "error.main" } : variant === "healthy" ? { bgcolor: "success.light", color: "success.dark", borderColor: "success.main" } : variant === "info" ? { bgcolor: "info.light", color: "info.dark", borderColor: "info.main" } : { bgcolor: "background.paper", color: "text.primary", borderColor: "divider" }
  return <Box sx={{ display: "flex", alignItems: "center", gap: 1.5, border: 1, borderRadius: 2, p: 2, boxShadow: 3, ...tone }} {...props}>{children}</Box>
}
export function ToastTitle({ children, ...props }: { children: ReactNode } & React.HTMLAttributes<HTMLHeadingElement>) { return <Typography component="h3" sx={{ fontWeight: 700 }} {...props}>{children}</Typography> }
export function ToastDescription({ children, ...props }: { children: ReactNode } & React.HTMLAttributes<HTMLParagraphElement>) { return <Typography component="p" variant="body2" color="text.secondary" {...props}>{children}</Typography> }
