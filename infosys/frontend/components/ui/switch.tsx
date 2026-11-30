"use client"
import MuiSwitch from "@mui/material/Switch"
export function Switch({ checked = false, onCheckedChange, sx, inputProps, ...props }: { checked?: boolean; onCheckedChange?: (checked: boolean) => void; sx?: Record<string, any>; inputProps?: Record<string, any> }) { return <MuiSwitch checked={checked} onChange={(_, value) => onCheckedChange?.(value)} sx={sx} slotProps={{ input: inputProps }} {...props} /> }
