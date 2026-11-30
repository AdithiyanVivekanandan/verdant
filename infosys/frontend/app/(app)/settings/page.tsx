"use client"

import Box from "@mui/material/Box"
import { useEffect, useState } from "react"
import Link from "@/components/ui/link"
import { useRouter } from "next/navigation"
import { useTranslation } from "react-i18next"
import { ChevronRight, LogOut, Save, ShieldCheck } from "lucide-react"
import { api } from "@/lib/api"
import { createBrowserSupabaseClient } from "@/lib/supabase/client"
import { useLanguage } from "@/components/layout/i18n-provider"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Select, SelectOption } from "@/components/ui/select"
import { Separator } from "@/components/ui/separator"
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import type { Language } from "@/lib/i18n"
import type { Profile } from "@/lib/types"

export default function SettingsPage() {
  const { t } = useTranslation()
  const router = useRouter()
  const { language, setLanguage } = useLanguage()
  const [profile, setProfile] = useState<Profile | null>(null)
  const [form, setForm] = useState({ full_name: "", preferred_language: "en" as Language, theme_preference: "system" as "light" | "dark" | "system" })
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [success, setSuccess] = useState("")
  const [error, setError] = useState("")
  const [logoutOpen, setLogoutOpen] = useState(false)

  useEffect(() => {
    api.get<Profile>("/api/v1/auth/me")
      .then((data) => {
        setProfile(data)
        setForm({
          full_name: data.full_name,
          preferred_language: (data.preferred_language as Language) || "en",
          theme_preference: (data.theme_preference as "light" | "dark" | "system") || "system",
        })
      })
      .catch((err: any) => setError(err.message || t("errors.networkError")))
      .finally(() => setLoading(false))
  }, [])

  function applyTheme(theme: "light" | "dark" | "system") {
    localStorage.setItem("theme", theme)
    const dark = theme === "dark" || (theme === "system" && window.matchMedia("(prefers-color-scheme: dark)").matches)
    document.documentElement.classList.toggle("dark", dark)
  }

  async function handleSubmit(event: React.FormEvent) {
    event.preventDefault()
    setSaving(true)
    setError("")
    setSuccess("")
    try {
      const updated = await api.patch<Profile>("/api/v1/auth/me", {
        full_name: form.full_name.trim(),
        preferred_language: form.preferred_language,
        theme_preference: form.theme_preference,
      })
      setProfile(updated)
      setLanguage(form.preferred_language)
      applyTheme(form.theme_preference)
      setSuccess(t("settings.updated"))
    } catch (err: any) {
      setError(typeof err?.body?.detail === "string" ? err.body.detail : t("errors.serverError"))
    } finally {
      setSaving(false)
    }
  }

  async function handleSignOut() {
    await createBrowserSupabaseClient().auth.signOut()
    router.push("/auth/login")
  }

  if (loading) return <Box component="p" sx={{"py":"40px","fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>{t("common.loading")}</Box>

  return (
    <Box component="div" sx={{"mx":"auto","& > :not(style) ~ :not(style)":{"marginTop":"24px"}}}>
      <Box component="header">
        <Box component="h1" sx={{"fontSize":24,"fontWeight":700,"letterSpacing":"-.025em"}}>{t("settings.title")}</Box>
        <Box component="p" sx={{"mt":"4px","fontSize":14,"color":"var(--mui-palette-text-secondary)"}}>{t("settings.subtitle")}</Box>
      </Box>

      {error && <Box component="div" role="alert" sx={{"borderRadius":"8px","borderColor":"var(--mui-palette-error-main)","borderWidth":1,"backgroundColor":"color-mix(in srgb, var(--mui-palette-error-main) 5%, transparent)","p":"16px","fontSize":14,"color":"var(--mui-palette-error-main)"}}>{error}</Box>}
      {success && <Box component="div" role="status" sx={{"borderRadius":"8px","borderColor":"color-mix(in srgb, var(--mui-palette-success-main) 40%, transparent)","borderWidth":1,"backgroundColor":"color-mix(in srgb, var(--mui-palette-success-main) 5%, transparent)","p":"16px","fontSize":14}}>{success}</Box>}

      <Box component="form" onSubmit={handleSubmit} sx={{"& > :not(style) ~ :not(style)":{"marginTop":"24px"}}}>
        <Card>
          <CardHeader><CardTitle sx={{"fontSize":18}}>{t("settings.profile")}</CardTitle></CardHeader>
          <CardContent sx={{"& > :not(style) ~ :not(style)":{"marginTop":"16px"}}}>
            <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"6px"}}}>
              <Label htmlFor="full_name">{t("settings.fullName")}</Label>
              <Input id="full_name" required value={form.full_name} onChange={(event) => setForm({ ...form, full_name: event.target.value })} autoComplete="name" />
            </Box>
            <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"6px"}}}>
              <Label htmlFor="email">{t("settings.email")}</Label>
              <Input id="email" type="email" value={profile?.email || ""} readOnly disabled sx={{"backgroundColor":"color-mix(in srgb, var(--mui-palette-action-hover) 50%, transparent)"}} />
              <Box component="p" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{t("settings.emailReadOnly")}</Box>
            </Box>
            <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"6px"}}}>
              <Label htmlFor="language">{t("settings.preferredLanguage")}</Label>
              <Select id="language" value={form.preferred_language} onChange={(event) => setForm({ ...form, preferred_language: event.target.value as Language })}>
                <SelectOption value="en">English</SelectOption>
                <SelectOption value="hi">हिन्दी</SelectOption>
                <SelectOption value="kn">ಕನ್ನಡ</SelectOption>
                <SelectOption value="ta">தமிழ்</SelectOption>
              </Select>
            </Box>
            <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"6px"}}}>
              <Label htmlFor="theme">{t("settings.theme")}</Label>
              <Select id="theme" value={form.theme_preference} onChange={(event) => setForm({ ...form, theme_preference: event.target.value as typeof form.theme_preference })}>
                <SelectOption value="system">{t("settings.themeSystem")}</SelectOption>
                <SelectOption value="light">{t("settings.themeLight")}</SelectOption>
                <SelectOption value="dark">{t("settings.themeDark")}</SelectOption>
              </Select>
            </Box>
            <Button type="submit" loading={saving}>
              <Save style={{"marginRight":"6px","height":"16px","width":"16px"}} aria-hidden="true" />
              {t("common.save")}
            </Button>
          </CardContent>
        </Card>
      </Box>

      <Card>
        <CardHeader><CardTitle sx={{"fontSize":18}}>{t("settings.account")}</CardTitle></CardHeader>
        <CardContent sx={{"& > :not(style) ~ :not(style)":{"marginTop":"12px"}}}>
          <Link href="/settings/password" sx={{"display":"flex","alignItems":"center","justifyContent":"space-between","borderRadius":"6px","borderColor":"var(--mui-palette-divider)","borderWidth":1,"p":"12px","fontSize":14}}>
            <Box component="span" sx={{"display":"flex","alignItems":"center","gap":"8px"}}><ShieldCheck style={{"height":"16px","width":"16px"}} aria-hidden="true" />{t("settings.changePassword")}</Box>
            <ChevronRight style={{"height":"16px","width":"16px"}} aria-hidden="true" />
          </Link>
          <Link href="/onboarding" sx={{"display":"flex","alignItems":"center","justifyContent":"space-between","borderRadius":"6px","borderColor":"var(--mui-palette-divider)","borderWidth":1,"p":"12px","fontSize":14}}>
            <Box component="span">{t("onboarding.title")}</Box>
            <ChevronRight style={{"height":"16px","width":"16px"}} aria-hidden="true" />
          </Link>
          <Separator />
          <Button variant="outline" sx={{"width":"100%","color":"var(--mui-palette-error-main)"}} onClick={() => setLogoutOpen(true)}>
            <LogOut style={{"marginRight":"6px","height":"16px","width":"16px"}} aria-hidden="true" />{t("settings.logout")}
          </Button>
        </CardContent>
      </Card>

      <Box component="p" sx={{"fontSize":12,"color":"var(--mui-palette-text-secondary)"}}>{t("settings.onlySavedPreferences")}</Box>

      {logoutOpen && (
        <Dialog role="alertdialog" aria-modal={true} aria-labelledby="logout-title">
          <DialogContent>
            <DialogHeader>
              <DialogTitle id="logout-title">{t("settings.logout")}</DialogTitle>
              <DialogDescription>{t("settings.logoutConfirm")}</DialogDescription>
            </DialogHeader>
            <Box component="div" sx={{"mt":"16px","display":"flex","justifyContent":"end","gap":"8px"}}>
              <Button variant="outline" onClick={() => setLogoutOpen(false)}>{t("common.cancel")}</Button>
              <Button variant="destructive" onClick={handleSignOut}>{t("settings.logout")}</Button>
            </Box>
          </DialogContent>
        </Dialog>
      )}
    </Box>
  )
}
