"use client"
import * as React from "react"
import TextField from "@mui/material/TextField"
import type { TextFieldProps } from "@mui/material/TextField"
type InputProps = Omit<TextFieldProps, "sx" | "inputProps"> & { sx?: Record<string, any>; min?: number | string; max?: number | string; step?: number | string; minLength?: number; maxLength?: number; inputMode?: React.HTMLAttributes<HTMLInputElement>["inputMode"]; readOnly?: boolean }
export const Input = React.forwardRef<HTMLInputElement, InputProps>(({ sx, min, max, step, minLength, maxLength, inputMode, readOnly, ...props }, ref) => <TextField {...props} inputRef={ref} slotProps={{ htmlInput: { min, max, step, minLength, maxLength, inputMode, readOnly } }} sx={sx} fullWidth size="medium" />)
Input.displayName = "Input"
