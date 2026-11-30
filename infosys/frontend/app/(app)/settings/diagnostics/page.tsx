"use client"

import Alert from "@mui/material/Alert"
import Box from "@mui/material/Box"
import { useEffect, useState } from "react"
import { useTranslation } from "react-i18next"
import { api } from "@/lib/api"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Skeleton } from "@/components/ui/skeleton"
import { Badge } from "@/components/ui/badge"
import { formatDateTime, formatNumber } from "@/lib/utils"
import type { ModelStatus } from "@/lib/types"

export default function DiagnosticsPage() {
  const { t, i18n } = useTranslation()
  const [model, setModel] = useState<ModelStatus | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState("")

  useEffect(() => {
    api.get<ModelStatus>("/api/v1/ml/models/status")
      .then(setModel)
      .catch((err: unknown) => setError(err instanceof Error ? err.message : t("errors.networkError")))
      .finally(() => setLoading(false))
  }, [t])

  return <Box sx={{ display: "grid", gap: 2.5 }}>
    <Box component="header">
      <Box component="h1" sx={{ fontSize: { xs: 22, md: 26 }, fontWeight: 700 }}>{t("settings.diagnostics")}</Box>
      <Box component="p" sx={{ mt: 0.5, color: "text.secondary", fontSize: 14 }}>{t("settings.diagnosticsSubtitle")}</Box>
    </Box>
    {error && <Alert severity="error">{error}</Alert>}
    {loading ? <Skeleton variant="rounded" height={220} /> : model ? <Card>
      <CardHeader sx={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 2 }}>
        <CardTitle sx={{ fontSize: 16 }}>{t("dashboard.modelTransparencyTitle")}</CardTitle>
        <Badge variant={model.status === "validated" ? "healthy" : "caution"}>{t(`model.status.${model.status}`)}</Badge>
      </CardHeader>
      <CardContent sx={{ display: "grid", gap: 2 }}>
        <Box component="p" sx={{ color: "text.secondary", fontSize: 14 }}>{model.note}</Box>
        <Box component="dl" sx={{ display: "grid", gridTemplateColumns: { xs: "repeat(2, minmax(0, 1fr))", sm: "repeat(4, minmax(0, 1fr))" }, gap: 2 }}>
          <Detail label={t("model.activePredictor")} value={model.active_predictor} />
          <Detail label={t("model.trainingSamples")} value={formatNumber(model.training_samples ?? 0, i18n.language)} />
          <Detail label={t("model.requiredSamples")} value={formatNumber(model.minimum_production_requirements.min_training_samples, i18n.language)} />
          <Detail label={t("model.spanDays")} value={String(model.minimum_production_requirements.actual_span_days)} />
        </Box>
        {model.trained_at && <Box component="p" sx={{ color: "text.secondary", fontSize: 13 }}>{t("common.lastUpdated")}: {formatDateTime(model.trained_at, i18n.language)}</Box>}
        {model.data_limitations.length > 0 && <Box component="ul" sx={{ pl: 2.5, color: "text.secondary", fontSize: 14 }}>{model.data_limitations.map((limitation) => <Box component="li" key={limitation}>{limitation}</Box>)}</Box>}
      </CardContent>
    </Card> : !error ? <Alert severity="info">{t("common.noData")}</Alert> : null}
  </Box>
}

function Detail({ label, value }: { label: string; value: string }) {
  return <Box><Box component="dt" sx={{ color: "text.secondary", fontSize: 13 }}>{label}</Box><Box component="dd" sx={{ mt: 0.5, fontSize: 16, fontWeight: 650, overflowWrap: "anywhere" }}>{value}</Box></Box>
}
