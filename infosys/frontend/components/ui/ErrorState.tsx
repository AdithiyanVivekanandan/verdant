import React from "react"
import { AlertCircle, RotateCw } from "lucide-react"

export function ErrorState({
  title = "Unable to load data",
  message,
  onRetry,
  retryLabel = "Retry",
}: {
  title?: string
  message: string
  onRetry?: () => void
  retryLabel?: string
}) {
  return (
    <div
      role="alert"
      className="v-card p-5 border border-[var(--status-danger-text)]/25 bg-[var(--status-danger-bg)]/50 flex flex-col sm:flex-row sm:items-center justify-between gap-3"
    >
      <div className="flex items-start gap-3">
        <AlertCircle size={18} className="text-[var(--status-danger-text)] shrink-0 mt-0.5" />
        <div className="space-y-0.5">
          <div className="text-[14px] font-semibold text-[var(--status-danger-text)]">{title}</div>
          <div className="text-[13px] text-[var(--text-secondary)]">{message}</div>
        </div>
      </div>
      {onRetry && (
        <button
          type="button"
          onClick={onRetry}
          className="v-btn-secondary shrink-0 min-h-[44px] px-4"
        >
          <RotateCw size={14} />
          <span>{retryLabel}</span>
        </button>
      )}
    </div>
  )
}
