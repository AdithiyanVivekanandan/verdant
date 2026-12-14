import React from "react"
import Link from "next/link"
import { ArrowLeft } from "lucide-react"

export function PageHeader({
  title,
  subtitle,
  backHref,
  backLabel,
  actions,
}: {
  title: React.ReactNode
  subtitle?: React.ReactNode
  backHref?: string
  backLabel?: string
  actions?: React.ReactNode
}) {
  return (
    <header className="flex flex-col sm:flex-row sm:items-end justify-between gap-3 pb-1">
      <div className="min-w-0 space-y-1">
        {backHref && (
          <Link
            href={backHref}
            className="inline-flex items-center gap-1.5 text-[12.5px] font-medium text-[var(--text-secondary)] hover:text-[var(--accent)] transition-colors mb-1"
          >
            <ArrowLeft size={14} />
            <span>{backLabel || "Back"}</span>
          </Link>
        )}
        <h1 className="font-editorial text-[24px] sm:text-[28px] font-semibold tracking-[-0.02em] text-[var(--text-primary)] leading-[1.15]">
          {title}
        </h1>
        {subtitle && (
          <p className="text-[13.5px] text-[var(--text-secondary)] leading-relaxed">{subtitle}</p>
        )}
      </div>
      {actions && (
        <div className="flex flex-wrap items-center gap-2 shrink-0">{actions}</div>
      )}
    </header>
  )
}
