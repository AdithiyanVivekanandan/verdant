"use client"
import * as React from "react"
import MuiDialog from "@mui/material/Dialog"
import MuiDialogContent from "@mui/material/DialogContent"
import Typography from "@mui/material/Typography"
import Box from "@mui/material/Box"
import IconButton from "@mui/material/IconButton"
import Close from "@mui/icons-material/Close"
export function Dialog({ children, role = "dialog", ...props }: { children: React.ReactNode; role?: "dialog" | "alertdialog"; "aria-labelledby"?: string; "aria-describedby"?: string; "aria-modal"?: boolean }) { return <MuiDialog open fullWidth maxWidth="sm" role={role} {...props}>{children}</MuiDialog> }
export function DialogContent({ children, ...props }: { children: React.ReactNode; id?: string }) { return <MuiDialogContent sx={{ p: 3 }} {...props}>{children}</MuiDialogContent> }
export function DialogHeader({ children, ...props }: { children: React.ReactNode; id?: string }) { return <Box sx={{ display: "grid", gap: 1.5, mb: 2 }} {...props}>{children}</Box> }
export function DialogTitle({ children, ...props }: { children: React.ReactNode; id?: string }) { return <Typography variant="h6" component="h2" sx={{ fontWeight: 700 }} {...props}>{children}</Typography> }
export function DialogDescription({ children, ...props }: { children: React.ReactNode; id?: string }) { return <Typography variant="body2" color="text.secondary" {...props}>{children}</Typography> }
export function DialogClose({ onClick, disabled, "aria-label": ariaLabel = "Close" }: { onClick?: React.MouseEventHandler<HTMLButtonElement>; disabled?: boolean; "aria-label"?: string }) { return <IconButton aria-label={ariaLabel} disabled={disabled} onClick={onClick} sx={{ position: "absolute", right: 1, top: 1 }}><Close fontSize="small" /></IconButton> }
