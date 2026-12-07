"use client"

import React, { useEffect, useState } from "react"
import Link from "next/link"
import { AppShell } from "@/components/AppShell"
import { api } from "@/lib/api"
import { Plus } from "lucide-react"

export default function FieldsPage() {
  const [fields, setFields] = useState<any[]>([])
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    api.get<any[]>("/api/v1/dashboard/fields").then(setFields).catch(() => {}).finally(() => setLoading(false))
  }, [])

  return (
    <AppShell>
      <div className="space-y-5">
        <div className="flex items-center justify-between">
          <div>
            <h1 className="font-editorial text-[24px] font-semibold">My Fields</h1>
            <p className="text-[13.5px] text-[var(--text-secondary)]">All registered plots and live moisture status</p>
          </div>
          <Link href="/fields/new" className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-[var(--accent)] text-white text-[13px] font-semibold">
            <Plus size={15} /> Register Field
          </Link>
        </div>

        {loading ? (
          <div className="v-card p-6 text-[13.5px] text-[var(--text-muted)]">Loading fields...</div>
        ) : fields.length === 0 ? (
          <div className="v-card p-6 text-[13.5px] text-[var(--text-secondary)]">No fields registered yet.</div>
        ) : (
          <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
            {fields.map((f) => (
              <Link key={f.id} href={`/fields/${f.id}`} className="v-card p-5 hover:border-[var(--accent)] transition-colors block space-y-2">
                <div className="flex items-center justify-between">
                  <h2 className="font-semibold text-[16px]">{f.field_name}</h2>
                  <span className="text-[12px] px-2 py-0.5 rounded-full bg-[var(--bg-raised)] font-medium">{f.status}</span>
                </div>
                <div className="text-[13px] text-[var(--text-secondary)]">
                  {f.crop_type} · {f.soil_type} · {f.area_acres} acres
                </div>
                <div className="text-[14px] font-semibold text-[var(--accent)]">
                  {f.latest_moisture != null ? `${f.latest_moisture}% moisture` : "No reading yet"}
                </div>
                <div className="text-[12.5px] text-[var(--text-muted)]">{f.status_reason}</div>
              </Link>
            ))}
          </div>
        )}
      </div>
    </AppShell>
  )
}
