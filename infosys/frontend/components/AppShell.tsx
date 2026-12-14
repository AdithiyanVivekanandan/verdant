"use client"

import React, { useEffect, useState } from "react"
import Link from "next/link"
import { usePathname, useRouter } from "next/navigation"
import {
  LayoutGrid,
  Map as MapIcon,
  Activity,
  Sprout,
  CloudSun,
  FileText,
  MessageSquare,
  Settings,
  Plus,
  LogOut,
  Mic,
  MoreHorizontal,
  X,
  Sun,
  Moon,
  Bell,
  ShieldCheck,
  HelpCircle,
} from "lucide-react"
import { VerdantLogo } from "@/components/VerdantLogo"
import { VoiceAssistant } from "@/components/VoiceAssistant"
import { api, setAuthToken } from "@/lib/api"
import { unsubscribeBrowserPush } from "@/lib/pushNotifications"
import { Lang, useI18n } from "@/lib/i18n"

export function AppShell({ children }: { children: React.ReactNode }) {
  const pathname = usePathname()
  const router = useRouter()
  const { lang, setLang, t } = useI18n()
  const [dark, setDark] = useState(false)
  const [moreOpen, setMoreOpen] = useState(false)
  const [voiceOpen, setVoiceOpen] = useState(false)
  const [unreadAlerts, setUnreadAlerts] = useState<number>(0)

  const NAV_ITEMS = [
    { href: "/", label: t("nav.home"), icon: LayoutGrid },
    { href: "/fields", label: t("nav.fields"), icon: MapIcon },
    { href: "/readings", label: t("nav.readings"), icon: Activity },
    { href: "/guidance", label: t("nav.guidance"), icon: Sprout },
    { href: "/weather", label: t("nav.weather"), icon: CloudSun },
    { href: "/alerts", label: t("nav.alerts"), icon: Bell, badge: unreadAlerts },
    { href: "/reports", label: t("nav.reports"), icon: FileText },
    { href: "/chat", label: t("nav.chat"), icon: MessageSquare },
    { href: "/supervisor", label: t("nav.supervisor"), icon: ShieldCheck },
    { href: "/settings", label: t("nav.settings"), icon: Settings },
    { href: "/help", label: t("nav.help"), icon: HelpCircle },
  ]

  const MOBILE_PRIMARY = [
    { href: "/", label: t("nav.home"), icon: LayoutGrid },
    { href: "/fields", label: t("nav.fields"), icon: MapIcon },
    { href: "/weather", label: t("nav.weather"), icon: CloudSun },
    { href: "/chat", label: t("nav.chat"), icon: MessageSquare },
  ]

  useEffect(() => {
    const saved = typeof window !== "undefined" ? localStorage.getItem("verdant_theme") : null
    const isDark = saved === "dark"
    setDark(isDark)
    document.documentElement.classList.toggle("dark", isDark)
  }, [])

  useEffect(() => {
    api
      .get<any[]>("/api/v1/alerts?status=active")
      .then((list) => setUnreadAlerts(Array.isArray(list) ? list.length : 0))
      .catch(() => {})
  }, [pathname])

  function toggleTheme() {
    const next = !dark
    setDark(next)
    localStorage.setItem("verdant_theme", next ? "dark" : "light")
    document.documentElement.classList.toggle("dark", next)
  }

  function cycleLang() {
    const order: Lang[] = ["en", "hi", "kn"]
    const next = order[(order.indexOf(lang) + 1) % order.length]
    setLang(next)
  }

  async function signOut() {
    try {
      await unsubscribeBrowserPush()
    } catch {
      // The browser may be offline. Logging out still clears the session.
    } finally {
      setAuthToken(null)
      router.replace("/login")
    }
  }

  function isActive(href: string) {
    if (href === "/") return pathname === "/" || pathname === "/dashboard"
    return pathname === href || pathname.startsWith(`${href}/`)
  }

  return (
    <div className="min-h-screen flex bg-[var(--bg-page)] text-[var(--text-primary)] overflow-x-hidden">
      {/* Desktop Sidebar */}
      <aside className="hidden lg:flex lg:flex-col lg:w-[244px] lg:fixed lg:inset-y-0 border-r border-[var(--border-hairline)] bg-[var(--bg-card)] z-30">
        <div className="px-5 py-5 border-b border-[var(--border-hairline)] flex items-center justify-between gap-2">
          <Link href="/" className="min-w-0">
            <VerdantLogo size={34} />
          </Link>
          <button
            type="button"
            onClick={toggleTheme}
            aria-label={t("nav.theme")}
            className="p-2 rounded-lg text-[var(--text-secondary)] hover:bg-[var(--bg-raised)] transition-colors"
          >
            {dark ? <Sun size={16} /> : <Moon size={16} />}
          </button>
        </div>

        <nav className="flex-1 overflow-y-auto px-3 py-4 space-y-1">
          {NAV_ITEMS.map((item) => {
            const Icon = item.icon
            const active = isActive(item.href)
            return (
              <Link
                key={item.href}
                href={item.href}
                className={`flex items-center justify-between gap-3 px-3 py-2.5 rounded-xl text-[13.5px] font-medium transition-colors ${
                  active
                    ? "bg-[var(--accent-soft)] text-[var(--accent)] font-semibold"
                    : "text-[var(--text-secondary)] hover:bg-[var(--bg-raised)] hover:text-[var(--text-primary)]"
                }`}
              >
                <span className="flex items-center gap-3 min-w-0">
                  <Icon size={17} className="shrink-0" />
                  <span className="truncate">{item.label}</span>
                </span>
                {typeof item.badge === "number" && item.badge > 0 && (
                  <span className="px-1.5 py-0.5 rounded-full text-[10.5px] font-semibold mono bg-[var(--status-danger-bg)] text-[var(--status-danger-text)]">
                    {item.badge}
                  </span>
                )}
              </Link>
            )
          })}

          <div className="pt-3 mt-3 border-t border-[var(--border-hairline)] space-y-1.5">
            <Link
              href="/fields/new"
              className="flex items-center gap-3 px-3 py-2.5 rounded-xl text-[13.5px] font-semibold text-[var(--accent)] hover:bg-[var(--accent-soft)] transition-colors"
            >
              <Plus size={17} />
              <span>{t("nav.registerField")}</span>
            </Link>
            <button
              type="button"
              onClick={() => setVoiceOpen(true)}
              className="w-full flex items-center gap-3 px-3 py-2.5 rounded-xl text-[13.5px] font-semibold bg-[var(--accent)] text-white hover:bg-[var(--accent-hover)] transition-colors"
            >
              <Mic size={17} />
              <span>{t("nav.speak")}</span>
            </button>
          </div>
        </nav>

        <div className="p-3 border-t border-[var(--border-hairline)] flex items-center justify-between gap-2">
          <button
            type="button"
            onClick={cycleLang}
            className="px-2.5 py-2 rounded-xl text-[12px] font-semibold bg-[var(--bg-raised)] text-[var(--text-primary)] hover:bg-[var(--accent-soft)] transition-colors uppercase"
            title={t("nav.switchLanguageDesktop")}
          >
            {lang}
          </button>
          <button
            type="button"
            onClick={signOut}
            className="flex-1 flex items-center gap-2 px-3 py-2 rounded-xl text-[13px] text-[var(--text-secondary)] hover:bg-[var(--bg-raised)] transition-colors"
          >
            <LogOut size={15} />
            <span>{t("nav.signOut")}</span>
          </button>
        </div>
      </aside>

      {/* Mobile Top Header */}
      <header className="lg:hidden fixed top-0 inset-x-0 h-14 bg-[var(--bg-card)]/95 backdrop-blur border-b border-[var(--border-hairline)] px-3 sm:px-4 flex items-center justify-between z-30">
        <Link href="/" className="min-w-0 shrink-0">
          <VerdantLogo size={28} wordmarkClass="text-[17px]" />
        </Link>
        <div className="flex items-center gap-1.5">
          <button
            type="button"
            onClick={() => setVoiceOpen(true)}
            className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-full bg-[var(--accent)] text-white text-[12px] font-semibold min-h-[36px]"
          >
            <Mic size={13} />
            <span className="hidden xs:inline">{t("nav.speak")}</span>
          </button>
          <button
            type="button"
            onClick={cycleLang}
            aria-label={t("nav.switchLanguage")}
            className="px-2 py-1.5 rounded-lg bg-[var(--bg-raised)] text-[var(--text-primary)] text-[11.5px] font-semibold uppercase min-h-[36px]"
          >
            {lang}
          </button>
          <Link
            href="/alerts"
            aria-label={t("nav.alerts")}
            className="relative p-2 rounded-lg text-[var(--text-secondary)] hover:bg-[var(--bg-raised)] min-h-[36px] flex items-center justify-center"
          >
            <Bell size={17} />
            {unreadAlerts > 0 && (
              <span className="absolute top-1 right-1 w-2 h-2 rounded-full bg-[var(--status-danger-text)]" />
            )}
          </Link>
          <button
            type="button"
            onClick={toggleTheme}
            aria-label={t("nav.theme")}
            className="p-2 rounded-lg text-[var(--text-secondary)] hover:bg-[var(--bg-raised)] min-h-[36px] flex items-center justify-center"
          >
            {dark ? <Sun size={17} /> : <Moon size={17} />}
          </button>
        </div>
      </header>

      {/* Main Content */}
      <main className="flex-1 lg:pl-[244px] pt-14 pb-20 lg:pt-0 lg:pb-0 min-w-0">
        <div className="max-w-[1240px] mx-auto px-3.5 sm:px-6 lg:px-8 py-5 sm:py-7">
          {children}
        </div>
      </main>

      {/* Mobile Bottom Navigation */}
      <nav className="lg:hidden fixed bottom-0 inset-x-0 h-16 bg-[var(--bg-card)]/95 backdrop-blur border-t border-[var(--border-hairline)] grid grid-cols-5 z-30">
        {MOBILE_PRIMARY.map((item) => {
          const Icon = item.icon
          const active = isActive(item.href)
          return (
            <Link
              key={item.href}
              href={item.href}
              className={`flex flex-col items-center justify-center gap-0.5 text-[11px] font-medium min-w-0 ${
                active ? "text-[var(--accent)] font-semibold" : "text-[var(--text-secondary)]"
              }`}
            >
              <Icon size={18} />
              <span className="truncate max-w-full px-1">{item.label}</span>
            </Link>
          )
        })}
        <button
          type="button"
          onClick={() => setMoreOpen(true)}
          className="flex flex-col items-center justify-center gap-0.5 text-[11px] font-medium text-[var(--text-secondary)]"
        >
          <MoreHorizontal size={18} />
          <span>{t("nav.more")}</span>
        </button>
      </nav>

      {/* Mobile More Drawer */}
      {moreOpen && (
        <div className="lg:hidden fixed inset-0 z-40 bg-black/40 flex items-end" onClick={() => setMoreOpen(false)}>
          <div
            className="w-full bg-[var(--bg-card)] rounded-t-2xl p-5 space-y-3 max-h-[82vh] overflow-y-auto"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between pb-2 border-b border-[var(--border-hairline)]">
              <span className="font-semibold text-[15px]">{t("nav.more")}</span>
              <button
                type="button"
                onClick={() => setMoreOpen(false)}
                aria-label={t("nav.closeMenu")}
                className="p-2 rounded-lg hover:bg-[var(--bg-raised)]"
              >
                <X size={18} />
              </button>
            </div>
            <div className="grid grid-cols-2 gap-2">
              {NAV_ITEMS.map((item) => {
                const Icon = item.icon
                return (
                  <Link
                    key={item.href}
                    href={item.href}
                    onClick={() => setMoreOpen(false)}
                    className="flex items-center justify-between gap-2 p-3 rounded-xl bg-[var(--bg-raised)] text-[13.5px] font-medium min-h-[44px]"
                  >
                    <span className="flex items-center gap-2 min-w-0">
                      <Icon size={16} className="text-[var(--accent)] shrink-0" />
                      <span className="truncate">{item.label}</span>
                    </span>
                    {typeof item.badge === "number" && item.badge > 0 && (
                      <span className="px-1.5 py-0.5 rounded-full text-[10px] font-semibold mono bg-[var(--status-danger-bg)] text-[var(--status-danger-text)]">
                        {item.badge}
                      </span>
                    )}
                  </Link>
                )
              })}
              <Link
                href="/fields/new"
                onClick={() => setMoreOpen(false)}
                className="flex items-center gap-2 p-3 rounded-xl bg-[var(--accent-soft)] text-[var(--accent)] text-[13.5px] font-semibold min-h-[44px]"
              >
                <Plus size={16} />
                <span className="truncate">{t("nav.registerField")}</span>
              </Link>
            </div>
            <button
              type="button"
              onClick={signOut}
              className="w-full flex items-center justify-center gap-2 p-3 rounded-xl border border-[var(--border-hairline)] text-[13.5px] font-medium text-[var(--text-secondary)] min-h-[44px]"
            >
              <LogOut size={16} />
              <span>{t("nav.signOut")}</span>
            </button>
          </div>
        </div>
      )}

      <VoiceAssistant open={voiceOpen} onClose={() => setVoiceOpen(false)} />
    </div>
  )
}
