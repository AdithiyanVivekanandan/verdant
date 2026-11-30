"use client"
import Chip from "@mui/material/Chip"
import type { ChipProps } from "@mui/material/Chip"
import type { ReactNode } from "react"
export function Badge({ sx, variant = "default", children, ...props }: { sx?: Record<string, any>; variant?: "default" | "secondary" | "destructive" | "caution" | "healthy" | "info"; children: ReactNode } & Omit<React.HTMLAttributes<HTMLDivElement>, "color">) {
  const color: ChipProps["color"] = variant === "destructive" ? "error" : variant === "caution" ? "warning" : variant === "healthy" ? "success" : variant === "info" ? "info" : variant === "secondary" ? "secondary" : "default"
  return <Chip label={children} color={color} size="small" variant={variant === "default" ? "outlined" : "filled"} sx={{ width: "fit-content", fontWeight: 650, ...(variant === "default" ? { bgcolor: "action.hover" } : {}), ...sx }} {...props} />
}
