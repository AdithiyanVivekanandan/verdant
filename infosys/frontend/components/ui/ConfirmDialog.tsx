"use client"

import React from "react"

export function ConfirmDialog({
  open,
  title,
  description,
  confirmLabel = "Confirm",
  cancelLabel = "Cancel",
  destructive = false,
  loading = false,
  onConfirm,
  onCancel,
}: {
  open: boolean
  title: string
  description: string
  confirmLabel?: string
  cancelLabel?: string
  destructive?: boolean
  loading?: boolean
  onConfirm: () => void
  onCancel: () => void
}) {
  if (!open) return null

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4" role="dialog" aria-modal="true">
      <div className="v-card max-w-md w-full p-6 space-y-4 shadow-xl">
        <div className="space-y-1.5">
          <h3 className="text-[17px] font-semibold text-[var(--text-primary)]">{title}</h3>
          <p className="text-[13.5px] text-[var(--text-secondary)] leading-relaxed">{description}</p>
        </div>
        <div className="flex flex-wrap justify-end gap-2 pt-2">
          <button type="button" onClick={onCancel} disabled={loading} className="v-btn-secondary min-h-[44px] px-4">
            {cancelLabel}
          </button>
          <button
            type="button"
            onClick={onConfirm}
            disabled={loading}
            className={`min-h-[44px] px-4 rounded-lg text-[13.5px] font-semibold text-white transition-colors ${
              destructive
                ? "bg-[var(--status-danger-text)] hover:opacity-90"
                : "bg-[var(--accent)] hover:bg-[var(--accent-hover)]"
            }`}
          >
            {loading ? "Working..." : confirmLabel}
          </button>
        </div>
      </div>
    </div>
  )
}
