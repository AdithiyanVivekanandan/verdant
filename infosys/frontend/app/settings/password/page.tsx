"use client"

import { useI18n } from "@/lib/i18n"

import { AppShell } from "@/components/AppShell"
import { PageHeader } from "@/components/ui/PageHeader"
import { Shield } from "lucide-react"

export default function PasswordSettingsPage() {
  const { t } = useI18n()
  return (
    <AppShell>
      <div className="max-w-lg space-y-5">
        <PageHeader
          title={t("auth.security")}
          subtitle={t("auth.managed")}
          backHref="/settings"
          backLabel="Settings"
        />
        <div className="v-card p-5 space-y-3 text-[13.5px] text-[var(--text-secondary)]">
          <div className="flex items-center gap-2 font-semibold text-[var(--text-primary)]">
            <Shield size={17} className="text-[var(--accent)]" />
            <span>{t("auth.recovery")}</span>
          </div>
          <p className="leading-relaxed">{t("auth.recoveryMail")} </p>
        </div>
      </div>
    </AppShell>
  )
}
