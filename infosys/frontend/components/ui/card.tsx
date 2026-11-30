"use client"
import * as React from "react"
import MuiCard from "@mui/material/Card"
import MuiCardContent from "@mui/material/CardContent"
import Typography from "@mui/material/Typography"
import Box from "@mui/material/Box"
type Props = { sx?: Record<string, any> }
export function Card({ sx, ...props }: Props & React.HTMLAttributes<HTMLDivElement>) { return <MuiCard sx={{ borderRadius: 1, bgcolor: "background.paper", ...sx }} {...props} /> }
export function CardHeader({ sx, children, ...props }: Props & React.HTMLAttributes<HTMLDivElement>) { return <Box sx={{ p: 2.5, pb: 1.5, ...sx }} {...props}>{children}</Box> }
export function CardTitle({ sx, children, ...props }: Props & React.HTMLAttributes<HTMLHeadingElement>) { return <Typography variant="h6" component="h3" sx={{ fontSize: "1.125rem", fontWeight: 650, ...sx }} {...props}>{children}</Typography> }
export function CardContent({ sx, ...props }: Props & React.HTMLAttributes<HTMLDivElement>) { return <MuiCardContent sx={{ px: 2.5, pb: 2.5, "&:last-child": { pb: 2.5 }, ...sx }} {...props} /> }
export function CardFooter({ sx, ...props }: Props & React.HTMLAttributes<HTMLDivElement>) { return <Box sx={{ display: "flex", alignItems: "center", p: 2.5, pt: 0, ...sx }} {...props} /> }
