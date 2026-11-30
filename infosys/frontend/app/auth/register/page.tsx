"use client"

import Box from "@mui/material/Box"
import { useState } from "react"
import { useTranslation } from "react-i18next"
import { useRouter } from "next/navigation"
import Link from "@/components/ui/link"
import { Mail, Lock, Eye, EyeOff } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Select, SelectOption } from "@/components/ui/select"
import { Checkbox } from "@/components/ui/checkbox"
import { createBrowserSupabaseClient } from "@/lib/supabase/client"

const LANGUAGES = [
  { code: "en", name: "English" },
  { code: "hi", name: "हिन्दी" },
  { code: "kn", name: "ಕನ್ನಡ" },
]

export default function Register() {
  const { t } = useTranslation()
  const router = useRouter()
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState("")
  const [form, setForm] = useState({
    full_name: "",
    email: "",
    password: "",
    confirm_password: "",
    preferred_language: "en",
    terms: false,
  })
  const [showPassword, setShowPassword] = useState(false)
  const supabase = createBrowserSupabaseClient()

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setError("")
    setLoading(true)
    if (form.password !== form.confirm_password) {
      setError(t("common.passwordsDoNotMatch"))
      setLoading(false)
      return
    }
    if (!form.terms) {
      setError(t("auth.termsRequired"))
      setLoading(false)
      return
    }
    try {
      const { data, error: supabaseError } = await supabase.auth.signUp({
        email: form.email,
        password: form.password,
        options: {
          data: {
            full_name: form.full_name,
            preferred_language: form.preferred_language,
          },
          emailRedirectTo: `${window.location.origin}/auth/callback`,
        },
      })
      if (supabaseError) throw supabaseError
      router.push("/auth/login?registered=1")
    } catch (err: any) {
      setError(err.message || t("auth.emailExists"))
    } finally {
      setLoading(false)
    }
  }

  return (
    <Box component="div" sx={{"display":"flex","minHeight":"100vh","alignItems":"center","justifyContent":"center","backgroundColor":"var(--mui-palette-background-default)","px":"16px"}}>
      <Box component="div" sx={{"width":"100%"}}>
        <Box component="div" sx={{"display":"flex","flexDirection":"column","alignItems":"center","gap":"8px","mb":"32px"}}>
          <Box component="div" sx={{"borderRadius":"6px","backgroundColor":"var(--mui-palette-primary-main)","p":"12px"}}>
            <svg
              width="28"
              height="28"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              strokeWidth="2.5"
              strokeLinecap="round"
              strokeLinejoin="round"
              style={{"color":"var(--mui-palette-primary-contrastText)"}}
            >
              <path d="M12 2L3 7v6c0 5 5 5 5 5h1c4 0 4-4 4-4s0-4 4-4 4 4 4 4c0 0 5 0 5-5V7l-9-5z" />
            </svg>
          </Box>
          <Box component="h1" sx={{"fontSize":24,"fontWeight":700}}>{t("auth.registerTitle")}</Box>
          <Box component="p" sx={{"color":"var(--mui-palette-text-secondary)","fontSize":14}}>{t("auth.registerSubtitle")}</Box>
        </Box>

        {error && (
          <Box component="div" sx={{"mb":"24px","p":"16px","borderRadius":"8px","borderColor":"var(--mui-palette-error-main)","borderWidth":1,"backgroundColor":"color-mix(in srgb, var(--mui-palette-error-main) 5%, transparent)","color":"var(--mui-palette-error-main)","fontSize":14}}>
            {error}
          </Box>
        )}

        <Box component="form" onSubmit={handleSubmit} sx={{"& > :not(style) ~ :not(style)":{"marginTop":"16px"}}}>
          <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"8px"}}}>
            <Label htmlFor="full_name">{t("auth.fullName")}</Label>
            <Input
              id="full_name"
              required
              value={form.full_name}
              onChange={(e) => setForm({ ...form, full_name: e.target.value })}
              placeholder={t("auth.fullName")}
              sx={{"width":"100%"}}
            />
          </Box>
          <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"8px"}}}>
            <Label htmlFor="email">{t("common.email")}</Label>
            <Input
              id="email"
              type="email"
              required
              value={form.email}
              onChange={(e) => setForm({ ...form, email: e.target.value })}
              placeholder="name@example.com"
              sx={{"width":"100%"}}
            />
          </Box>
          <Box component="div" sx={{"position":"relative","& > :not(style) ~ :not(style)":{"marginTop":"8px"}}}>
            <Label htmlFor="password">{t("auth.password")}</Label>
            <Input
              id="password"
              type={showPassword ? "text" : "password"}
              required
              minLength={6}
              value={form.password}
              onChange={(e) => setForm({ ...form, password: e.target.value })}
              sx={{"width":"100%","pr":"40px"}}
            />
            <Box component="button"
              type="button"
              onClick={() => setShowPassword(!showPassword)}
              sx={{"position":"absolute","right":12,"transform":"translateY(-50%)","color":"var(--mui-palette-text-secondary)","&:hover":{"color":"var(--mui-palette-text-primary)"}}}
              aria-label="Toggle password visibility"
            >
              {showPassword ? <EyeOff style={{"width":"16px","height":"16px"}} /> : <Eye style={{"width":"16px","height":"16px"}} />}
            </Box>
          </Box>
          <Box component="div" sx={{"position":"relative","& > :not(style) ~ :not(style)":{"marginTop":"8px"}}}>
            <Label htmlFor="confirm_password">{t("auth.confirmPassword")}</Label>
            <Input
              id="confirm_password"
              type={showPassword ? "text" : "password"}
              required
              value={form.confirm_password}
              onChange={(e) => setForm({ ...form, confirm_password: e.target.value })}
              sx={{"width":"100%","pr":"40px"}}
            />
          </Box>
          <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"8px"}}}>
            <Label htmlFor="preferred_language">{t("auth.preferredLanguage")}</Label>
            <Select
              id="preferred_language"
              required
              value={form.preferred_language}
              onChange={(e) => setForm({ ...form, preferred_language: e.target.value })}
              sx={{"width":"100%"}}
            >
              {LANGUAGES.map((l) => (
                <SelectOption key={l.code} value={l.code}>
                  {l.name}
                </SelectOption>
              ))}
            </Select>
          </Box>
          <Box component="div" sx={{"display":"flex","alignItems":"start","& > :not(style) ~ :not(style)":{"marginTop":"8px"}}}>
            <Checkbox
              id="terms"
              checked={form.terms}
              onCheckedChange={(v) => setForm({ ...form, terms: v })}
            />
            <Label htmlFor="terms" sx={{"fontSize":14,"color":"color-mix(in srgb, var(--mui-palette-text-primary) 80%, transparent)"}}>
              {t("auth.terms")}
            </Label>
          </Box>
          <Button type="submit" loading={loading} sx={{"width":"100%"}}>
            {t("auth.register")}
          </Button>
        </Box>

        <Box component="p" sx={{"mt":"24px","fontSize":14,"color":"color-mix(in srgb, var(--mui-palette-text-primary) 70%, transparent)"}}>
          {t("auth.alreadyHaveAccount")} <Link href="/auth/login" sx={{"color":"var(--mui-palette-primary-main)","fontWeight":500,"&:hover":{"textDecoration":"underline"}}}>{t("auth.loginLink")}</Link>
        </Box>
      </Box>
    </Box>
  )
}
