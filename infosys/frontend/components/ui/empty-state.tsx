import Box from "@mui/material/Box"
import type { ReactNode } from "react"

export function EmptyState({
  icon,
  title,
  description,
  action,
}: {
  icon?: ReactNode
  title: string
  description?: string
  action?: ReactNode
}) {
  return (
    <Box component="div" sx={{"display":"flex","flexDirection":"column","alignItems":"center","justifyContent":"center","borderRadius":"8px","borderColor":"var(--mui-palette-divider)","borderWidth":1,"borderStyle":"dashed","px":"24px","py":"48px"}}>
      {icon && <Box component="div" sx={{"mb":"12px","color":"var(--mui-palette-text-secondary)"}}>{icon}</Box>}
      <Box component="p" sx={{"fontWeight":500}}>{title}</Box>
      {description && <Box component="p" sx={{"mt":"4px","fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>{description}</Box>}
      {action && <Box component="div" sx={{"mt":"16px"}}>{action}</Box>}
    </Box>
  )
}
