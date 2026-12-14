"use client"

import React, { useEffect, useState } from "react"
import { I18nProvider, useI18n } from "@/lib/i18n"
import { ToastProvider } from "@/components/ui/Toast"

import { registerServiceWorker } from "@/lib/serviceWorker"

function ConnectionStatus() {
  const { t } = useI18n()
  const [offline, setOffline] = useState(false)

  useEffect(() => {
    const updateConnection = () => setOffline(!navigator.onLine)
    updateConnection()
    window.addEventListener("online", updateConnection)
    window.addEventListener("offline", updateConnection)
    if ("serviceWorker" in navigator && window.isSecureContext) {
      void registerServiceWorker().catch(() => console.warn("Verdant offline setup failed."))
    }
    return () => {
      window.removeEventListener("online", updateConnection)
      window.removeEventListener("offline", updateConnection)
    }
  }, [])

  return <div role="status" className={offline ? "bg-[var(--bg-raised)] px-4 py-2 text-center text-sm" : "sr-only"}>
    {offline ? t("connection.offline") : ""}
  </div>
}

export function Providers({ children }: { children: React.ReactNode }) {
  return (
    <I18nProvider>
      <ConnectionStatus />
      <ToastProvider>{children}</ToastProvider>
    </I18nProvider>
  )
}
