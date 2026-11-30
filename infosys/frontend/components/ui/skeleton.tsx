"use client"
import MuiSkeleton from "@mui/material/Skeleton"
export function Skeleton({ sx, ...props }: React.ComponentProps<typeof MuiSkeleton>) { return <MuiSkeleton animation="wave" variant="rounded" sx={{ borderRadius: 2, ...sx }} {...props} /> }
