"use client"

import React, { useCallback, useEffect, useMemo, useState } from "react"
import Link from "next/link"
import { AppShell } from "@/components/AppShell"
import { FieldCard, FieldSummaryItem } from "@/components/FieldCard"
import { PageHeader } from "@/components/ui/PageHeader"
import { CardSkeleton } from "@/components/ui/Skeleton"
import { EmptyState } from "@/components/ui/EmptyState"
import { ErrorState } from "@/components/ui/ErrorState"
import { useI18n } from "@/lib/i18n"
import { api } from "@/lib/api"
import { Plus, Search, Sprout } from "lucide-react"

type FilterTab = "all" | "water" | "healthy" | "stale"

export default function FieldsPage() {
  const { t } = useI18n()
  const [fields, setFields] = useState<FieldSummaryItem[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState("")
  const [query, setQuery] = useState("")
  const [tab, setTab] = useState<FilterTab>("all")

  const load = useCallback(async () => {
    setLoading(true)
    setError("")
    try {
      const res = await api.get<FieldSummaryItem[]>("/api/v1/dashboard/fields")
      setFields(Array.isArray(res) ? res : [])
    } catch (err: any) {
      setError(err?.message || "Failed to load fields.")
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    load()
  }, [load])

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase()
    return fields.filter((f) => {
      const s = (f.status || "").toLowerCase()
      if (tab === "water" && !s.includes("water") && !s.includes("dry") && !s.includes("critical")) return false
      if (tab === "healthy" && !s.includes("healthy") && !s.includes("ok")) return false
      if (tab === "stale" && !s.includes("stale")) return false
      if (!q) return true
      return (
        f.field_name.toLowerCase().includes(q) ||
        f.crop_type.toLowerCase().includes(q) ||
        f.soil_type.toLowerCase().includes(q)
      )
    })
  }, [fields, query, tab])

  const tabs: { key: FilterTab; label: string }[] = [
    { key: "all", label: t("fields.all") },
    { key: "water", label: t("fields.needsWater") },
    { key: "healthy", label: t("fields.healthy") },
    { key: "stale", label: t("fields.stale") },
  ]

  return (
    <AppShell>
      <div className="space-y-5">
        <PageHeader
          title={t("fields.title")}
          subtitle={t("fields.subtitle")}
          actions={
            <Link href="/fields/new" className="v-btn-primary min-h-[44px] px-4 text-[13.5px]">
              <Plus size={15} />
              <span>{t("nav.registerField")}</span>
            </Link>
          }
        />

        <div className="flex flex-col sm:flex-row gap-3">
          <div className="relative flex-1">
            <Search size={16} className="absolute left-3.5 top-1/2 -translate-y-1/2 text-[var(--text-muted)]" />
            <input
              type="search"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder={t("fields.search")}
              className="v-input pl-10 min-h-[44px]"
            />
          </div>
          <div className="flex flex-wrap gap-1.5">
            {tabs.map((item) => (
              <button
                key={item.key}
                type="button"
                onClick={() => setTab(item.key)}
                className={`min-h-[44px] px-3.5 rounded-lg text-[13px] font-medium transition-colors ${
                  tab === item.key
                    ? "bg-[var(--accent)] text-white"
                    : "bg-[var(--bg-card)] border border-[var(--border-hairline)] text-[var(--text-secondary)] hover:bg-[var(--bg-raised)]"
                }`}
              >
                {item.label}
              </button>
            ))}
          </div>
        </div>

        {error && <ErrorState message={error} onRetry={load} retryLabel={t("common.retry")} />}

        {loading ? (
          <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
            {[1, 2, 3, 4].map((i) => (
              <CardSkeleton key={i} lines={3} />
            ))}
          </div>
        ) : fields.length === 0 ? (
          <EmptyState
            icon={<Sprout size={22} />}
            title={t("home.noFields")}
            description={t("fields.registerFirst")}
            actionLabel={t("nav.registerField")}
            actionHref="/fields/new"
          />
        ) : filtered.length === 0 ? (
          <EmptyState
            icon={<Search size={20} />}
            title={t("fields.none")}
            description={t("fields.clearFilters")}
            actionLabel="Reset filters"
            onAction={() => {
              setQuery("")
              setTab("all")
            }}
          />
        ) : (
          <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
            {filtered.map((f) => (
              <FieldCard key={f.id} field={f} />
            ))}
          </div>
        )}
      </div>
    </AppShell>
  )
}
