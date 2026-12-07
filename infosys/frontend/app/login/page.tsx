"use client"

import React, { useState } from "react"
import Link from "next/link"
import { useRouter } from "next/navigation"
import { Eye, EyeOff } from "lucide-react"
import { VerdantLogo } from "@/components/VerdantLogo"
import { api, ApiError, setAuthToken } from "@/lib/api"

export default function LoginPage() {
  const router = useRouter()
  const [email, setEmail] = useState("")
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
        { email: email.trim(), password },
        { skipAuth: true }
      )
      if (res?.access_token) {
        setAuthToken(res.access_token)
        router.push("/")
      } else {
        setError("Authentication response did not include an access token.")
      }
    } catch (err: any) {
      setError(err instanceof ApiError ? err.message : "Sign-in failed. Check your email and password.")
    } finally {
      setLoading(false)
    }
  }

  async function handleDevWorkspaceLogin() {
    setError("")
    setLoading(true)
    try {
      setAuthToken("demo-token")
      await api.get("/api/v1/auth/me")
      router.push("/")
    } catch (err: any) {
      setAuthToken(null)
      setError(err instanceof ApiError ? err.message : "Development workspace login is unavailable on this server.")
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="min-h-screen w-full flex items-center justify-center bg-[var(--bg-page)] px-4 py-12">
      <div className="w-full max-w-4xl grid grid-cols-1 md:grid-cols-12 gap-8 items-center">
        <div className="md:col-span-6 space-y-5">
          <VerdantLogo size={48} showTagline={true} wordmarkClass="text-[30px]" />

          <h1 className="font-editorial text-[30px] sm:text-[34px] font-medium tracking-[-0.025em] text-[var(--text-primary)] leading-[1.14]">
            Know when to water each field, and how much.
          </h1>

          <p className="text-[13.5px] text-[var(--text-secondary)] leading-relaxed">
            Track soil moisture, check local rain forecasts, and see clear daily advice for every field in English, Hindi, or Kannada.
          </p>

          <div className="grid grid-cols-2 gap-3 pt-2 text-[12.5px]">
            <div className="v-card p-3.5">
              <div className="font-semibold text-[var(--text-primary)]">Clear daily advice</div>
              <p className="text-[var(--text-secondary)] mt-0.5">Soil moisture and upcoming rain combined into simple next steps</p>
            </div>
            <div className="v-card p-3.5">
              <div className="font-semibold text-[var(--text-primary)]">Speak or type</div>
              <p className="text-[var(--text-secondary)] mt-0.5">Ask about any field in English, Hindi, or Kannada</p>
            </div>
          </div>
        </div>

        <div className="md:col-span-6 v-card p-6 sm:p-7 space-y-5">
          <div>
            <h2 className="text-[18px] font-semibold text-[var(--text-primary)]">Sign in</h2>
            <p className="text-[12.5px] text-[var(--text-secondary)] mt-0.5">Use your Verdant / Supabase account credentials</p>
          </div>

          {error && (
            <div role="alert" className="rounded-lg border border-[var(--status-danger-text)]/30 bg-[var(--status-danger-bg)] p-3 text-[12.5px] text-[var(--status-danger-text)]">
              {error}
            </div>
          )}

          <form onSubmit={handleSubmit} className="space-y-4">
            <div>
              <label htmlFor="login-email" className="block text-[13px] font-medium text-[var(--text-primary)] mb-1">Email</label>
              <input
                id="login-email"
                type="email"
                required
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="you@farm.org"
                className="v-input min-h-[44px]"
              />
            </div>

            <div>
              <label htmlFor="login-pass" className="block text-[13px] font-medium text-[var(--text-primary)] mb-1">Password</label>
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
                  aria-label="Toggle password visibility"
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
              {loading ? "Signing in..." : "Sign in"}
            </button>
          </form>

          <div className="pt-2 border-t border-[var(--border-hairline)] space-y-3">
            <button
              type="button"
              disabled={loading}
              onClick={handleDevWorkspaceLogin}
              className="w-full min-h-[44px] rounded-lg border border-[var(--border-strong)] bg-[var(--bg-raised)] hover:bg-[var(--accent-soft)] text-[var(--text-primary)] font-medium text-[13px] transition-colors"
            >
              Development workspace login
            </button>

            <div className="text-center text-[12.5px] text-[var(--text-secondary)]">
              Don&apos;t have an account?{" "}
              <Link href="/auth/register" className="text-[var(--accent)] font-semibold hover:underline">
                Create account
              </Link>
            </div>
          </div>
        </div>
      </div>
    </div>
  )
}
