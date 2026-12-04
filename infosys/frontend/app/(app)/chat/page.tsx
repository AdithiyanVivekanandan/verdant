"use client"

import dynamic from "next/dynamic"
import Box from "@mui/material/Box"
import { Skeleton } from "@/components/ui/skeleton"
import { useTranslation } from "react-i18next"

const SarvamChatbot = dynamic(
  () => import("@/components/chatbot/sarvam-chatbot").then((m) => m.SarvamChatbot),
  {
    ssr: false,
    loading: () => <Skeleton className="h-[420px] w-full rounded-xl" />,
  }
)

export default function AskVerdantPage() {
  const { t } = useTranslation()
  return (
    <Box sx={{ maxWidth: 960, mx: "auto", py: 1 }}>
      <Box sx={{ mb: 2 }}>
        <Box component="h1" sx={{ fontSize: { xs: "1.35rem", md: "1.65rem" }, fontWeight: 700, mb: 0.5 }}>
          {t("nav.askVerdant") === "nav.askVerdant" ? "Ask Verdant" : t("nav.askVerdant")}
        </Box>
        <Box component="p" sx={{ fontSize: "0.9375rem", color: "text.secondary" }}>
          Evidence-grounded agricultural guidance across all your fields in English, Hindi, and Kannada.
        </Box>
      </Box>
      <SarvamChatbot />
    </Box>
  )
}
