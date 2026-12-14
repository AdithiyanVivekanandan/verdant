import React from "react"
import Link from "next/link"

export function EmptyState({
  icon,
  title,
  description,
  actionLabel,
  actionHref,
  onAction,
}: {
  icon?: React.ReactNode
  title: string
  description?: string
  actionLabel?: string
  actionHref?: string
  onAction?: () => void
}) {
  return (
    <div className="v-card p-6 sm:p-8 text-center flex flex-col items-center justify-center gap-3">
      {icon && (
        <div className="w-11 h-11 rounded-full bg-[var(--bg-raised)] flex items-center justify-center text-[var(--accent)]">
          {icon}
        </div>
      )}
      <div className="space-y-1 max-w-md">
        <h3 className="text-[15px] font-semibold text-[var(--text-primary)]">{title}</h3>
        {description && <p className="text-[13px] text-[var(--text-secondary)]">{description}</p>}
      </div>
      {actionLabel && actionHref && (
        <Link href={actionHref} className="v-btn-primary mt-1 min-h-[44px]">
          {actionLabel}
        </Link>
      )}
      {actionLabel && onAction && !actionHref && (
        <button type="button" onClick={onAction} className="v-btn-primary mt-1 min-h-[44px]">
          {actionLabel}
        </button>
      )}
    </div>
  )
}
