"use client"
import FormLabel from "@mui/material/FormLabel"
export function Label({ sx, htmlFor, id, children }: { sx?: Record<string, any>; htmlFor?: string; id?: string; children?: React.ReactNode }) { return <FormLabel htmlFor={htmlFor} id={id} sx={{ color: "text.primary", fontSize: "0.875rem", fontWeight: 600, ...sx }}>{children}</FormLabel> }
