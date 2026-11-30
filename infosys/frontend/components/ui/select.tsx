"use client"
import * as React from "react"
import TextField from "@mui/material/TextField"
import type { TextFieldProps } from "@mui/material/TextField"
import MenuItem from "@mui/material/MenuItem"
export function Select({ sx, children, ...props }: Omit<TextFieldProps, "sx" | "select" | "children"> & { sx?: Record<string, any>; children?: React.ReactNode }) { return <TextField {...props} select sx={sx} fullWidth>{children}</TextField> }
export function SelectOption({ value, children, disabled }: { value?: string | number; children?: React.ReactNode; disabled?: boolean }) { return <MenuItem value={value} disabled={disabled}>{children}</MenuItem> }
