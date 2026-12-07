"use client"

import React, { useEffect, useState } from "react"
import Link from "next/link"
import { usePathname, useRouter } from "next/navigation"
import {
  LayoutDashboard,
  Map,
  Activity,
  Sprout,
  Sun,
  FileText,
  MessageSquare,
  Settings,
  LogOut,
  Plus,
  WifiOff,
  HelpCircle,
  Menu,
  X,
  Mic,
  Moon,
  Bell,
  ShieldCheck,
} from "lucide-react"
import { VerdantLogo } from "@/components/VerdantLogo"
import { VoiceAssistant } from "@/components/VoiceAssistant"
import { getAuthToken, setAuthToken } from "@/lib/api"

const navItems = [
  { href: "/", label: "Home", icon: LayoutDashboard },
  { href: "/fields", label: "Fields", icon: Map },
  { href: "/alerts", label: "Alerts", icon: Bell },
  { href: "/readings", label: "Readings", icon: Activity },
  { href: "/guidance", label: "Guidance", icon: Sprout },
  { href: "/weather", label: "Weather", icon: Sun },
  { href: "/reports", label: "Reports", icon: FileText },
  { href: "/chat", label: "Ask Verdant", icon: MessageSquare },
  { href: "/supervisor", label: "Supervisor", icon: ShieldCheck },
  { href: "/settings", label: "Settings", icon: Settings },
  { href: "/help", label: "Help", icon: HelpCircle },
]

export function AppShell({ children }: { children: React.ReactNode }) {
  const pathname = usePathname()
  const router = useRouter()
  const [offline, setOffline] = useState(false)
  const [moreOpen, setMoreOpen] = useState(false)
  const [voiceOpen, setVoiceOpen] = useState(false)
  const [dark, setDark] = useState(false)

  useEffect(() => {
    const token = getAuthToken()
    if (!token) {
      router.replace("/login")
      return
    }
    const savedTheme = localStorage.getItem("verdant_theme")
    const isDark = savedTheme === "dark"
    setDark(isDark)
    document.documentElement.classList.toggle("dark", isDark)

    setOffline(!navigator.onLine)
    const on = () => setOffline(false)
    const off = () => setOffline(true)
    window.addEventListener("online", on)
    window.addEventListener("offline", off)
    return () => {
      window.removeEventListener("online", on)
      window.removeEventListener("offline", off)
    }
  }, [router])

  useEffect(() => {
    setMoreOpen(false)
  }, [pathname])

  function toggleTheme() {
    const next = !dark
    setDark(next)
    localStorage.setItem("verdant_theme", next ? "dark" : "light")
    document.documentElement.classList.toggle("dark", next)
  }

  function handleLogout() {
    setAuthToken(null)
    router.push("/login")
  }

  const isActive = (href: string) => (href === "/" ? pathname === "/" || pathname === "/dashboard" : pathname.startsWith(href))

  return (
    <div className="min-h-screen flex flex-col md:flex-row bg-[var(--bg-page)] text-[var(--text-primary)]">
      {/* Desktop Sidebar */}
      <aside className="hidden md:flex md:w-64 md:shrink-0 md:flex-col md:sticky md:top-0 md:h-screen border-r border-[var(--border-hairline)] bg-[var(--bg-card)] px-4 py-5 justify-between">
        <div className="space-y-6 overflow-y-auto no-scrollbar">
          <Link href="/" className="block px-1">
            <VerdantLogo size={38} showTagline />
          </Link>
          <nav className="space-y-1">
            {navItems.map((item) => {
              const Icon = item.icon
              const active = isActive(item.href)
              return (
                <Link
                  key={item.href}
                  href={item.href}
                  className={`flex items-center gap-3 px-3 h-10 rounded-lg text-[14px] font-medium transition-colors ${
                    active
                      ? "bg-[var(--accent-soft)] text-[var(--accent)] font-semibold"
                      : "text-[var(--text-secondary)] hover:bg-[var(--bg-raised)] hover:text-[var(--text-primary)]"
                  }`}
                >
                  <Icon size={18} strokeWidth={1.75} className="shrink-0" />
                  <span className="truncate">{item.label}</span>
                </Link>
              )
            })}
            <Link
              href="/fields/new"
              className="mt-2 flex items-center gap-3 px-3 h-10 rounded-lg text-[14px] font-semibold text-[var(--accent)] hover:bg-[var(--accent-soft)] transition-colors"
            >
              <Plus size={18} strokeWidth={2} className="shrink-0" />
              <span>Register Field</span>
            </Link>
          </nav>
        </div>

        <div className="pt-4 border-t border-[var(--border-hairline)] space-y-1">
          <button
            type="button"
            onClick={toggleTheme}
            className="flex items-center gap-3 px-3 h-10 rounded-lg text-[14px] font-medium text-[var(--text-secondary)] hover:bg-[var(--bg-raised)] w-full text-left transition-colors"
          >
            {dark ? <Sun size={18} strokeWidth={1.75} /> : <Moon size={18} strokeWidth={1.75} />}
            <span>{dark ? "Daylight Mode" : "Night Mode"}</span>
          </button>
          <button
            type="button"
            onClick={handleLogout}
            className="flex items-center gap-3 px-3 h-10 rounded-lg text-[14px] font-medium text-[var(--text-secondary)] hover:bg-[var(--bg-raised)] w-full text-left transition-colors"
          >
            <LogOut size={18} strokeWidth={1.75} />
            <span>Sign out</span>
          </button>
        </div>
      </aside>

      {/* Mobile Top Bar */}
      <header className="md:hidden sticky top-0 z-30 bg-[var(--bg-card)] border-b border-[var(--border-hairline)] px-4 h-14 flex items-center justify-between">
        <Link href="/" className="min-w-0">
          <VerdantLogo size={30} wordmarkClass="text-[19px]" />
        </Link>
        <div className="flex items-center gap-1.5">
          <button
            type="button"
            onClick={() => setVoiceOpen(true)}
            aria-label="Open Voice Assistant"
            className="inline-flex items-center gap-1.5 px-2.5 h-9 rounded-full bg-[var(--accent-soft)] text-[var(--accent)] text-[12.5px] font-semibold"
          >
            <Mic size={15} />
            <span>Voice</span>
          </button>
          <button
            type="button"
            onClick={toggleTheme}
            aria-label="Toggle theme"
            className="p-2 rounded-lg text-[var(--text-secondary)] hover:bg-[var(--bg-raised)]"
          >
            {dark ? <Sun size={18} /> : <Moon size={18} />}
          </button>
          <button
            type="button"
            onClick={() => setMoreOpen(true)}
            aria-label="Open navigation menu"
            className="p-2 rounded-lg text-[var(--text-secondary)] hover:bg-[var(--bg-raised)]"
          >
            <Menu size={20} />
          </button>
        </div>
      </header>

      {/* Main Content */}
      <main className="flex-1 min-w-0 pb-24 md:pb-10">
        {offline && (
          <div className="bg-[var(--status-warn-bg)] text-[var(--status-warn-text)] px-4 py-2 text-[13px] flex items-center gap-2 border-b border-[var(--border-hairline)]">
            <WifiOff size={15} />
            <span>You are offline. Showing cached data where available.</span>
          </div>
        )}
        <div className="max-w-6xl mx-auto px-4 sm:px-6 py-5 sm:py-6">{children}</div>
      </main>

      {/* Floating Voice & Quick Bot Button (Desktop) */}
      <button
        type="button"
        onClick={() => setVoiceOpen(true)}
        className="hidden md:inline-flex fixed bottom-6 right-6 z-40 items-center gap-2 px-4 py-3 rounded-full bg-[var(--accent)] hover:bg-[var(--accent-hover)] text-[var(--accent-fg)] shadow-lg text-[13.5px] font-semibold transition-colors"
      >
        <Mic size={17} />
        <span>Voice Assistant</span>
      </button>

      {/* Mobile Bottom Nav */}
      <nav className="md:hidden fixed bottom-0 inset-x-0 bg-[var(--bg-card)] border-t border-[var(--border-hairline)] grid grid-cols-5 py-1.5 z-40">
        {[
          { href: "/", label: "Home", icon: LayoutDashboard },
          { href: "/fields", label: "Fields", icon: Map },
          { href: "/readings", label: "Readings", icon: Activity },
          { href: "/chat", label: "Ask", icon: MessageSquare },
        ].map((item) => {
          const Icon = item.icon
          const active = isActive(item.href)
          return (
            <Link
              key={item.href}
              href={item.href}
              className={`flex flex-col items-center justify-center gap-0.5 py-1 text-[11px] font-medium ${
                active ? "text-[var(--accent)] font-semibold" : "text-[var(--text-muted)]"
              }`}
            >
              <Icon size={19} strokeWidth={1.75} />
              <span>{item.label}</span>
            </Link>
          )
        })}
        <button
          type="button"
          onClick={() => setMoreOpen(true)}
          className={`flex flex-col items-center justify-center gap-0.5 py-1 text-[11px] font-medium ${
            moreOpen ? "text-[var(--accent)] font-semibold" : "text-[var(--text-muted)]"
          }`}
        >
          <Menu size={19} strokeWidth={1.75} />
          <span>More</span>
        </button>
      </nav>

      {/* Mobile Slide-up Drawer for All Pages (Reports, Guidance, Weather, Help, Settings) */}
      {moreOpen && (
        <div className="md:hidden fixed inset-0 z-50 bg-black/40 flex items-end" onClick={() => setMoreOpen(false)}>
          <div
            className="w-full bg-[var(--bg-card)] rounded-t-2xl border-t border-[var(--border-hairline)] p-4 pb-8 space-y-4 max-h-[82vh] overflow-y-auto"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between">
              <VerdantLogo size={28} wordmarkClass="text-[18px]" />
              <button
                type="button"
                onClick={() => setMoreOpen(false)}
                className="p-2 rounded-lg text-[var(--text-secondary)] hover:bg-[var(--bg-raised)]"
              >
                <X size={20} />
              </button>
            </div>
            <div className="grid grid-cols-2 gap-2.5">
              {navItems.map((item) => {
                const Icon = item.icon
                const active = isActive(item.href)
                return (
                  <Link
                    key={item.href}
                    href={item.href}
                    className={`flex items-center gap-2.5 px-3.5 py-3 rounded-xl border text-[13.5px] font-medium ${
                      active
                        ? "bg-[var(--accent-soft)] border-[var(--accent)]/30 text-[var(--accent)] font-semibold"
                        : "bg-[var(--bg-raised)] border-[var(--border-hairline)] text-[var(--text-primary)]"
                    }`}
                  >
                    <Icon size={17} strokeWidth={1.75} />
                    <span>{item.label}</span>
                  </Link>
                )
              })}
              <Link
                href="/fields/new"
                className="flex items-center gap-2.5 px-3.5 py-3 rounded-xl border border-[var(--accent)]/30 bg-[var(--accent-soft)] text-[var(--accent)] text-[13.5px] font-semibold"
              >
                <Plus size={17} strokeWidth={2} />
                <span>Register Field</span>
              </Link>
              <button
                type="button"
                onClick={() => {
                  setMoreOpen(false)
                  setVoiceOpen(true)
                }}
                className="flex items-center gap-2.5 px-3.5 py-3 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-raised)] text-[var(--text-primary)] text-[13.5px] font-medium"
              >
                <Mic size={17} strokeWidth={1.75} />
                <span>Voice Bot</span>
              </button>
            </div>
            <button
              type="button"
              onClick={handleLogout}
              className="w-full flex items-center justify-center gap-2 py-2.5 rounded-xl border border-[var(--border-hairline)] text-[13.5px] font-medium text-[var(--text-secondary)]"
            >
              <LogOut size={16} />
              <span>Sign out</span>
            </button>
          </div>
        </div>
      )}

      <VoiceAssistant open={voiceOpen} onClose={() => setVoiceOpen(false)} />
    </div>
  )
}
