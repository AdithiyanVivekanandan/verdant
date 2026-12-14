"use client"

import { Lang, useI18n } from "@/lib/i18n"
import React, { useState } from "react"
import Link from "next/link"
import { useRouter } from "next/navigation"
import { Eye, EyeOff } from "lucide-react"
import { VerdantLogo } from "@/components/VerdantLogo"
import { api, authReturnPath, setAuthToken } from "@/lib/api"

export default function LoginPage() {
  const { lang, setLang, t } = useI18n()
  const router = useRouter()
  const [identifier, setIdentifier] = useState("")
  const [password, setPassword] = useState("")
  const [showPassword, setShowPassword] = useState(false)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState("")

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    setError("")
    setLoading(true)
    try {
      const res = await api.post<{ access_token?: string }>(
        "/api/v1/auth/login",
        { identifier: identifier.trim(), password },
        { skipAuth: true }
      )
      if (res?.access_token) {
        setAuthToken(res.access_token)
        const params = new URLSearchParams(window.location.search)
        const next = authReturnPath(params.get("next"))
        if (next) {
          router.push(next)
        } else {
          router.push(params.get("registered") === "1" ? "/settings?setup=notifications" : "/")
        }
      } else {
        setError("auth.loginFailed")
      }
    } catch {
      setError("auth.loginFailed")
    } finally {
      setLoading(false)
    }
  }



  return (
    <div className="min-h-screen w-full flex items-center justify-center bg-[var(--bg-page)] px-4 py-12">
      <div className="w-full max-w-4xl grid grid-cols-1 md:grid-cols-12 gap-8 items-center">
        <div className="md:col-span-6 space-y-5">
          <VerdantLogo size={48} showTagline={true} wordmarkClass="text-[30px]" />

          <h1 className="font-editorial text-[30px] sm:text-[34px] font-medium tracking-[-0.025em] text-[var(--text-primary)] leading-[1.14]">{t("auth.hero")} </h1>

          <p className="text-[13.5px] text-[var(--text-secondary)] leading-relaxed">{t("auth.intro")} </p>

          <div className="grid grid-cols-2 gap-3 pt-2 text-[12.5px]">
            <div className="v-card p-3.5">
              <div className="font-semibold text-[var(--text-primary)]">{t("auth.advice")}</div>
              <p className="text-[var(--text-secondary)] mt-0.5">{t("auth.adviceHint")}</p>
            </div>
            <div className="v-card p-3.5">
              <div className="font-semibold text-[var(--text-primary)]">{t("auth.voice")}</div>
              <p className="text-[var(--text-secondary)] mt-0.5">{t("auth.voiceHint")}</p>
            </div>
          </div>
        </div>

        <div className="md:col-span-6 v-card p-6 sm:p-7 space-y-5">
          <div>
            <select
              aria-label={t("common.language")}
              className="v-input mb-3 min-h-11 w-auto"
              value={lang}
              onChange={(event) => setLang(event.target.value as Lang)}
            >
              <option value="en">English</option>
              <option value="hi" lang="hi">हिन्दी</option>
              <option value="kn" lang="kn">ಕನ್ನಡ</option>
            </select>
            <h2 className="text-[18px] font-semibold text-[var(--text-primary)]">{t("auth.signIn")}</h2>
            <p className="text-[12.5px] text-[var(--text-secondary)] mt-0.5">{t("auth.loginHint")}</p>
          </div>

          {error && (
            <div role="alert" className="rounded-lg border border-[var(--status-danger-text)]/30 bg-[var(--status-danger-bg)] p-3 text-[12.5px] text-[var(--status-danger-text)]">
              {t(error)}
            </div>
          )}

          <form onSubmit={handleSubmit} className="space-y-4">
            <div>
              <label htmlFor="login-identifier" className="block text-[13px] font-medium text-[var(--text-primary)] mb-1">{t("auth.identifier")}</label>
              <input
                id="login-identifier"
                type="text"
                autoComplete="username"
                required
                value={identifier}
                onChange={(e) => setIdentifier(e.target.value)}
                placeholder="you@farm.org or 9876543210"
                className="v-input min-h-[44px]"
              />
            </div>

            <div>
              <label htmlFor="login-pass" className="block text-[13px] font-medium text-[var(--text-primary)] mb-1">{t("auth.password")}</label>
              <div className="relative">
                <input
                  id="login-pass"
                  type={showPassword ? "text" : "password"}
                  required
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder="••••••••"
                  className="v-input min-h-[44px] pr-10"
                />
                <button
                  type="button"
                  onClick={() => setShowPassword(!showPassword)}
                  className="absolute right-2.5 top-1/2 -translate-y-1/2 text-[var(--text-muted)] p-1"
                  aria-label={t("auth.showPassword")}
                >
                  {showPassword ? <EyeOff size={16} /> : <Eye size={16} />}
                </button>
              </div>
            </div>

            <button
              type="submit"
              disabled={loading}
              className="w-full min-h-[44px] rounded-lg bg-[var(--accent)] hover:bg-[var(--accent-hover)] text-white font-semibold text-[14px] transition-colors disabled:opacity-60"
            >
              {loading ? t("auth.signingIn") : t("auth.signIn")}
            </button>
          </form>

          <div className="pt-2 border-t border-[var(--border-hairline)] space-y-3">


            <div className="text-center text-[12.5px] text-[var(--text-secondary)]">{t("auth.noAccount")}{" "}
              <Link href="/auth/register" className="text-[var(--accent)] font-semibold hover:underline">{t("auth.create")} </Link>
            </div>
          </div>
        </div>
      </div>
    </div>
  )
}
