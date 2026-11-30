"use client"
import TextField from "@mui/material/TextField"
import type { TextFieldProps } from "@mui/material/TextField"
export function Textarea({ sx, ...props }: Omit<TextFieldProps, "sx" | "multiline" | "minRows"> & { sx?: Record<string, any> }) { return <TextField {...props} multiline minRows={3} fullWidth sx={sx} /> }
