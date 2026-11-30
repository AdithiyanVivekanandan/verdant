"use client"
import MuiCheckbox from "@mui/material/Checkbox"
import type { CheckboxProps as MuiCheckboxProps } from "@mui/material/Checkbox"
export function Checkbox({ checked, onCheckedChange, sx, ...props }: { checked?: boolean; onCheckedChange?: (checked: boolean) => void; sx?: Record<string, any> } & Omit<MuiCheckboxProps, "checked" | "onChange" | "sx">) {
  return <MuiCheckbox checked={checked} onChange={(event) => onCheckedChange?.(event.target.checked)} sx={sx} slotProps={{ input: { "aria-label": props["aria-label"] } }} {...props} />
}
