"use client"

import Box from "@mui/material/Box"
import { useEffect, useMemo, useState } from "react"
import Link from "@/components/ui/link"
import { useTranslation } from "react-i18next"
import { Map, Plus, Search } from "lucide-react"
import { api } from "@/lib/api"
import { Button } from "@/components/ui/button"
import { Card } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Select, SelectOption } from "@/components/ui/select"
import { Skeleton } from "@/components/ui/skeleton"
import { EmptyState } from "@/components/ui/empty-state"
import { FieldCard } from "@/components/fields/field-card"
import { STATUS_ORDER, isAttention } from "@/lib/status"
import type { FieldSummary } from "@/lib/types"

export default function FieldsPage() {
  const { t } = useTranslation()
  const [fields, setFields] = useState<FieldSummary[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState("")
  const [search, setSearch] = useState("")
  const [status, setStatus] = useState("all")

  useEffect(() => {
    loadFields()
  }, [])

  async function loadFields() {
    setLoading(true)
    setError("")
    try {
      const data = await api.get<FieldSummary[]>("/api/v1/dashboard/fields")
      setFields(data)
    } catch (err: any) {
      setError(err.message || t("errors.networkError"))
    } finally {
      setLoading(false)
    }
  }

  const filtered = useMemo(() => {
    const query = search.trim().toLowerCase()
    return fields
      .filter((field) => status === "all" || field.status === status)
      .filter((field) => !query || field.field_name.toLowerCase().includes(query) || field.crop_type.toLowerCase().includes(query))
      .sort((a, b) => Number(isAttention(b.status)) - Number(isAttention(a.status)))
  }, [fields, search, status])

  return (
    <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"24px"}}}>
      <Box component="header" sx={{"display":"flex","flexDirection":"column","justifyContent":"space-between","gap":"12px","sm":{"flexDirection":"row","alignItems":"end"}}}>
        <Box component="div">
          <Box component="h1" sx={{"fontSize":24,"fontWeight":700,"letterSpacing":"-.025em"}}>{t("fields.title")}</Box>
          <Box component="p" sx={{"mt":"4px","fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>{t("fields.subtitle")}</Box>
        </Box>
        <Button asChild>
          <Link href="/fields/new"><Plus style={{"marginRight":"6px","height":"16px","width":"16px"}} aria-hidden="true" />{t("fields.registerField")}</Link>
        </Button>
      </Box>

      {error && (
        <Box component="div" role="alert" sx={{"borderRadius":"8px","borderColor":"var(--mui-palette-error-main)","borderWidth":1,"backgroundColor":"color-mix(in srgb, var(--mui-palette-error-main) 5%, transparent)","p":"16px","fontSize":14,"color":"var(--mui-palette-error-main)"}}>
          {error}
          <Box component="button" type="button" onClick={loadFields} sx={{"ml":"8px","textDecoration":"underline"}}>{t("common.retry")}</Box>
        </Box>
      )}

      <Box component="div" sx={{"display":"flex","flexDirection":"column","gap":"12px","sm":{"flexDirection":"row"}}}>
        <Box component="div" sx={{"position":"relative","flex":"1"}}>
          <Search style={{"pointerEvents":"none","position":"absolute","left":12,"height":"16px","width":"16px","transform":"translateY(-50%)","color":"var(--mui-palette-text-secondary)"}} aria-hidden="true" />
          <Box component="label" htmlFor="field-search" sx={{"position":"absolute","width":1,"height":1,"padding":0,"margin":-1,"overflow":"hidden","clip":"rect(0, 0, 0, 0)","whiteSpace":"nowrap","border":0}}>{t("fields.search")}</Box>
          <Input
            id="field-search"
            value={search}
            onChange={(event) => setSearch(event.target.value)}
            placeholder={t("fields.search")}
            sx={{"pl":"36px"}}
          />
        </Box>
        <Box component="div" sx={{"sm":{"width":"224px"}}}>
          <Box component="label" htmlFor="status-filter" sx={{"position":"absolute","width":1,"height":1,"padding":0,"margin":-1,"overflow":"hidden","clip":"rect(0, 0, 0, 0)","whiteSpace":"nowrap","border":0}}>{t("common.status")}</Box>
          <Select id="status-filter" value={status} onChange={(event) => setStatus(event.target.value)} sx={{"width":"100%"}}>
            <SelectOption value="all">{t("fields.allStatuses")}</SelectOption>
            {STATUS_ORDER.map((value) => (
              <SelectOption key={value} value={value}>{t(`status.${value}`)}</SelectOption>
            ))}
          </Select>
        </Box>
      </Box>

      <Box component="p" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}} role="status">
        {t("fields.showingCount", { count: filtered.length, total: fields.length })}
      </Box>

      {loading ? (
        <Box component="div" sx={{"display":"grid","gap":"16px","sm":{"gridTemplateColumns":"repeat(2, minmax(0, 1fr))"},"xl":{"gridTemplateColumns":"repeat(3, minmax(0, 1fr))"}}}>
          {[1, 2, 3, 4].map((i) => <Card key={i} sx={{"p":"16px"}}><Skeleton sx={{"height":"144px","width":"100%"}} /></Card>)}
        </Box>
      ) : fields.length === 0 ? (
        <EmptyState
          icon={<Map style={{"height":"40px","width":"40px"}} />}
          title={t("fields.noData")}
          description={t("fields.noFieldsDescription")}
          action={<Button asChild><Link href="/fields/new">{t("fields.registerField")}</Link></Button>}
        />
      ) : filtered.length === 0 ? (
        <EmptyState
          icon={<Search style={{"height":"32px","width":"32px"}} />}
          title={t("fields.empty")}
          action={<Button variant="outline" onClick={() => { setSearch(""); setStatus("all") }}>{t("fields.clearFilters")}</Button>}
        />
      ) : (
        <Box component="div" sx={{"display":"grid","gap":"16px","sm":{"gridTemplateColumns":"repeat(2, minmax(0, 1fr))"},"xl":{"gridTemplateColumns":"repeat(3, minmax(0, 1fr))"}}}>
          {filtered.map((field) => <FieldCard key={field.id} field={field} />)}
        </Box>
      )}
    </Box>
  )
}
