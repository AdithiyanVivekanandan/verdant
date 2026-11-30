"use client"

import Box from "@mui/material/Box"
import { useEffect, useState } from "react"
import { WifiOff } from "lucide-react"
import { useTranslation } from "react-i18next"

export function OfflineBanner() {
  const { t } = useTranslation()
  const [offline, setOffline] = useState(false)

  useEffect(() => {
    const update = () => setOffline(!navigator.onLine)
    update()
    window.addEventListener("online", update)
    window.addEventListener("offline", update)
    return () => {
      window.removeEventListener("online", update)
      window.removeEventListener("offline", update)
    }
  }, [])

  if (!offline) return null

  return (
    <Box component="div"
      role="status"
      sx={{"display":"flex","alignItems":"start","gap":"8px","borderWidth":1,"borderColor":"color-mix(in srgb, var(--mui-palette-warning-main) 40%, transparent)","backgroundColor":"color-mix(in srgb, var(--mui-palette-warning-main) 15%, transparent)","px":"16px","py":"8px","fontSize":14,"color":"var(--mui-palette-text-primary)","sm":{"px":"24px"},"lg":{"px":"32px"}}}
    >
      <WifiOff style={{"marginTop":"2px","height":"16px","width":"16px","flexShrink":0}} aria-hidden="true" />
      <Box component="p">
        <Box component="span" sx={{"fontWeight":600}}>{t("connectivity.offlineTitle")}</Box>{" "}
        {t("connectivity.offlineBody")}
      </Box>
    </Box>
  )
}
