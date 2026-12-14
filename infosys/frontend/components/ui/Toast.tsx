"use client"

import { useI18n } from "@/lib/i18n"
import React, { createContext, useCallback, useContext, useState } from "react"
import { CheckCircle2, AlertCircle, Info, X } from "lucide-react"

interface ToastItem {
  id: number
  kind: "success" | "error" | "info"
  message: string
}

interface ToastCtx {
  success: (msg: string) => void
  error: (msg: string) => void
  info: (msg: string) => void
}

const Context = createContext<ToastCtx>({
  success: () => {},
  error: () => {},
  info: () => {},
})

export function ToastProvider({ children }: { children: React.ReactNode }) {
  const { t } = useI18n()
  const [items, setItems] = useState<ToastItem[]>([])

  const push = useCallback((kind: ToastItem["kind"], message: string) => {
    const id = Date.now() + Math.floor(Math.random() * 1000)
    setItems((prev) => [...prev.slice(-3), { id, kind, message }])
    setTimeout(() => {
      setItems((prev) => prev.filter((t) => t.id !== id))
    }, 4000)
  }, [])

  const apiObj: ToastCtx = {
    success: (m) => push("success", m),
    error: (m) => push("error", m),
    info: (m) => push("info", m),
  }

  return (
    <Context.Provider value={apiObj}>
      {children}
      <div className="fixed bottom-20 lg:bottom-5 right-4 left-4 sm:left-auto z-50 flex flex-col gap-2 sm:w-96 pointer-events-none">
        {items.map((item) => (
          <div
            key={item.id}
            role="status"
            className={`pointer-events-auto v-card px-4 py-3 shadow-lg flex items-center justify-between gap-3 border ${
              item.kind === "success"
                ? "border-[var(--status-ok-text)]/30 bg-[var(--status-ok-bg)] text-[var(--status-ok-text)]"
                : item.kind === "error"
                  ? "border-[var(--status-danger-text)]/30 bg-[var(--status-danger-bg)] text-[var(--status-danger-text)]"
                  : "border-[var(--border-strong)] bg-[var(--bg-card)] text-[var(--text-primary)]"
            }`}
          >
            <div className="flex items-center gap-2.5 text-[13px] font-medium min-w-0">
              {item.kind === "success" && <CheckCircle2 size={16} className="shrink-0" />}
              {item.kind === "error" && <AlertCircle size={16} className="shrink-0" />}
              {item.kind === "info" && <Info size={16} className="shrink-0 text-[var(--accent)]" />}
              <span className="truncate">{item.message}</span>
            </div>
            <button
              type="button"
              onClick={() => setItems((prev) => prev.filter((t) => t.id !== item.id))}
              aria-label={t("common.dismissNotification")}
              className="shrink-0 opacity-70 hover:opacity-100"
            >
              <X size={14} />
            </button>
          </div>
        ))}
      </div>
    </Context.Provider>
  )
}

export function useToast() {
  return useContext(Context)
}
