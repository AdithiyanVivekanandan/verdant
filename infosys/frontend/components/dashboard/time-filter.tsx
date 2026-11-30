"use client"
import TextField from "@mui/material/TextField"
import MenuItem from "@mui/material/MenuItem"
import type { TextFieldProps } from "@mui/material/TextField"
const OPTIONS = [
  { value: "24h", labelKey: "dashboard.chart.hours24" },
  { value: "7d", labelKey: "dashboard.chart.days7" },
  { value: "30d", labelKey: "dashboard.chart.days30" },
]
export function Dropdown({ value, onChange, t }: { value: "24h" | "7d" | "30d"; onChange: (v: "24h" | "7d" | "30d") => void; t: (key: string) => string }) {
  return <TextField select size="small" value={value} onChange={(event) => onChange(event.target.value as typeof value)} sx={{ minWidth: 120 }}>
    {OPTIONS.map((option) => <MenuItem key={option.value} value={option.value}>{t(option.labelKey)}</MenuItem>)}
  </TextField>
}
