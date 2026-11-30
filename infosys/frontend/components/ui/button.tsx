"use client"
import * as React from "react"
import NextLink from "next/link"
import MuiButton from "@mui/material/Button"
import type { ButtonProps as MuiButtonProps } from "@mui/material/Button"

type Variant = "default" | "destructive" | "outline" | "secondary" | "ghost" | "link" | "caution" | "healthy" | "info"
type Size = "default" | "sm" | "lg" | "icon"
export function Button({ sx, variant = "default", size = "default", disabled = false, loading = false, asChild = false, children, ...props }: { sx?: Record<string, any>; variant?: Variant; size?: Size; disabled?: boolean; loading?: boolean; asChild?: boolean; children: React.ReactNode } & Omit<React.ButtonHTMLAttributes<HTMLButtonElement>, "color">) {
  const child = asChild && React.isValidElement(children) ? children as React.ReactElement<{ href?: string; children?: React.ReactNode }> : null
  const muiVariant: MuiButtonProps["variant"] = variant === "outline" ? "outlined" : variant === "ghost" || variant === "link" ? "text" : "contained"
  const color: MuiButtonProps["color"] = variant === "destructive" ? "error" : variant === "caution" ? "warning" : variant === "healthy" ? "success" : variant === "info" ? "info" : variant === "secondary" ? "secondary" : "primary"
  return <MuiButton {...(props as MuiButtonProps)} component={child ? NextLink : "button"} href={child?.props.href} variant={muiVariant} color={color} size={size === "sm" || size === "icon" ? "small" : size === "lg" ? "large" : "medium"} disabled={disabled || loading} sx={{ ...(size === "icon" ? { minWidth: 44, width: 44, minHeight: 44, px: 0 } : {}), ...(variant === "link" ? { px: 0, minWidth: 0, textDecoration: "underline", textUnderlineOffset: 4 } : {}), ...(variant === "ghost" ? { color: "text.primary" } : {}), ...sx }}>{child ? child.props.children : children}</MuiButton>
}
