"use client"

import { useI18n } from "@/lib/i18n"
import Link from "next/link"
import { AppShell } from "@/components/AppShell"
import { PageHeader } from "@/components/ui/PageHeader"
import { Bell, Droplets, MapPin, MessageSquare } from "lucide-react"

export default function HelpPage() {
  const { t } = useI18n()
  const steps = [
    {
      icon: MapPin,
      title: t("help.register"),
      body: t("help.registerHint"),
      href: "/fields/new",
      cta: t("help.registerLink"),
    },
    {
      icon: Droplets,
      title: t("help.readings"),
      body: t("help.readingsHint"),
      href: "/readings",
      cta: t("help.readingsLink"),
    },
    {
      icon: Bell,
      title: t("help.alerts"),
      body: t("help.alertsHint"),
      href: "/settings",
      cta: t("help.settingsLink"),
    },
    {
      icon: MessageSquare,
      title: t("help.assistant"),
      body: t("help.assistantHint"),
      href: "/chat",
      cta: t("help.assistantLink"),
    },
  ]

  return (
    <AppShell>
      <div className="max-w-3xl space-y-6">
        <PageHeader
          title={t("help.title")}
          subtitle={t("help.intro")}
        />
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          {steps.map((step) => {
            const Icon = step.icon
            return (
              <div key={step.title} className="v-card p-5 flex flex-col justify-between gap-4">
                <div className="space-y-2">
                  <div className="w-9 h-9 rounded-xl bg-[var(--accent-soft)] text-[var(--accent)] flex items-center justify-center">
                    <Icon size={18} />
                  </div>
                  <h2 className="font-semibold text-[15.5px] text-[var(--text-primary)]">{step.title}</h2>
                  <p className="text-[13.5px] text-[var(--text-secondary)] leading-relaxed">{step.body}</p>
                </div>
                <Link href={step.href} className="text-[13px] font-semibold text-[var(--accent)] hover:underline">
                  {step.cta} →
                </Link>
              </div>
            )
          })}
        </div>
      </div>
    </AppShell>
  )
}
