"use client"

import { useI18n } from "@/lib/i18n"

import Link from "next/link"

export default function ForgotPasswordPage() {
  const { t } = useI18n()
  return (
    <div className="min-h-screen flex items-center justify-center bg-[var(--bg-page)] px-4">
      <div className="v-card p-6 max-w-md space-y-3">
        <h1 className="font-editorial text-[22px] font-semibold">{t("auth.reset")}</h1>
        <p className="text-[13.5px] text-[var(--text-secondary)]">{t("auth.resetHint")}</p>
        <Link href="/login" className="text-[var(--accent)] font-semibold text-[13px] hover:underline">{t("auth.backToLogin")}</Link>
      </div>
    </div>
  )
}
