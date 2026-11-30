"use client"
import Divider from "@mui/material/Divider"
export function Separator({ sx, ...props }: { sx?: Record<string, any> } & React.HTMLAttributes<HTMLHRElement>) { return <Divider sx={{ mx: -0.25, ...sx }} {...props} /> }
