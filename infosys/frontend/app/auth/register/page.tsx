"use client"

import React, { useState } from "react"
import Link from "next/link"
import { useRouter } from "next/navigation"
import { VerdantLogo } from "@/components/VerdantLogo"
import { api, ApiError } from "@/lib/api"

export default function RegisterPage() {
  const router = useRouter()
  const [fullName, setFullName] = useState("")
  const [email, setEmail] = useState("")
  const [password, setPassword] = useState("")
  const [language, setLanguage] = useState("en")
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState("")

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    setError("")
    setLoading(true)
    try {
      await api.post(
        "/api/v1/auth/register",
        { full_name: fullName.trim(), email: email.trim(), password, preferred_language: language },
        { skipAuth: true }
      )
      router.push("/login?registered=1")
    } catch (err: any) {
      setError(err instanceof ApiError ? err.message : "Registration failed.")
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="min-h-screen flex items-center justify-center bg-[var(--bg-page)] px-4 py-12">
      <div className="w-full max-w-md v-card p-6 sm:p-7 space-y-5">
        <VerdantLogo size={40} showTagline={true} />
        <h1 className="text-[20px] font-semibold">Create account</h1>
        {error && (
          <div className="rounded-lg bg-[var(--status-danger-bg)] text-[var(--status-danger-text)] p-3 text-[13px]">
            {error}
          </div>
        )}
        <form onSubmit={handleSubmit} className="space-y-4">
          <div>
            <label className="block text-[13px] font-medium mb-1">Full name</label>
            <input className="v-input min-h-[44px]" required value={fullName} onChange={(e) => setFullName(e.target.value)} placeholder="Ravi Kumar" />
          </div>
          <div>
            <label className="block text-[13px] font-medium mb-1">Email</label>
            <input className="v-input min-h-[44px]" type="email" required value={email} onChange={(e) => setEmail(e.target.value)} placeholder="you@farm.org" />
          </div>
          <div>
            <label className="block text-[13px] font-medium mb-1">Password (min 6 characters)</label>
            <input className="v-input min-h-[44px]" type="password" minLength={6} required value={password} onChange={(e) => setPassword(e.target.value)} />
          </div>
          <div>
            <label className="block text-[13px] font-medium mb-1">Preferred language</label>
            <select className="v-input min-h-[44px]" value={language} onChange={(e) => setLanguage(e.target.value)}>
              <option value="en">English</option>
              <option value="hi">हिन्दी (Hindi)</option>
              <option value="kn">ಕನ್ನಡ (Kannada)</option>
              <option value="ta">தமிழ் (Tamil)</option>
            </select>
          </div>
          <button type="submit" disabled={loading} className="w-full min-h-[44px] rounded-lg bg-[var(--accent)] text-white font-semibold text-[14px]">
            {loading ? "Creating account..." : "Create account"}
          </button>
        </form>
        <div className="text-center text-[13px] text-[var(--text-secondary)]">
          Already have an account?{" "}
          <Link href="/login" className="text-[var(--accent)] font-semibold hover:underline">Sign in</Link>
        </div>
      </div>
    </div>
  )
}
