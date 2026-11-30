"use client"
import LinearProgress from "@mui/material/LinearProgress"
export function Progress({ value, sx, ...props }: { value: number; sx?: Record<string, any> } & Omit<React.ComponentProps<typeof LinearProgress>, "value" | "sx">) { return <LinearProgress {...props} variant="determinate" value={Math.max(0, Math.min(100, value))} sx={{ height: 9, borderRadius: 99, ...sx }} /> }
