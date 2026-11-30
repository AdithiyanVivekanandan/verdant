"use client"

import Box from "@mui/material/Box"
import { useState } from "react"
import { useTranslation } from "react-i18next"
import { useRouter } from "next/navigation"
import Link from "@/components/ui/link"
import { Lock, ArrowLeft } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { createBrowserSupabaseClient } from "@/lib/supabase/client"

export default function ChangePasswordPage() {
  const { t } = useTranslation()
  const router = useRouter()
  const supabase = createBrowserSupabaseClient()
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState("")
  const [success, setSuccess] = useState("")
  const [currentPassword, setCurrentPassword] = useState("")
  const [newPassword, setNewPassword] = useState("")
  const [confirmPassword, setConfirmPassword] = useState("")

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setError("")
    setSuccess("")
    if (newPassword !== confirmPassword) {
      setError(t("common.passwordsDoNotMatch"))
      return
    }
    setLoading(true)
    try {
      const { error: supabaseError } = await supabase.auth.updateUser({
        password: newPassword,
      })
      if (supabaseError) throw supabaseError
      setSuccess(t("settings.updated"))
      setCurrentPassword("")
      setNewPassword("")
      setConfirmPassword("")
    } catch (err: any) {
      setError(err.message || t("errors.somethingWentWrong"))
    } finally {
      setLoading(false)
    }
  }

  return (
    <Box component="div" sx={{"display":"flex","minHeight":"100vh","alignItems":"center","justifyContent":"center","backgroundColor":"var(--mui-palette-background-default)","px":"16px"}}>
      <Box component="div" sx={{"width":"100%"}}>
        <Box component="div" sx={{"display":"flex","flexDirection":"column","alignItems":"center","gap":"8px","mb":"32px"}}>
          <Box component="div" sx={{"borderRadius":"6px","backgroundColor":"var(--mui-palette-primary-main)","p":"12px"}}>
            <Lock style={{"width":"32px","height":"32px","color":"var(--mui-palette-primary-contrastText)"}} />
          </Box>
          <Box component="h1" sx={{"fontSize":24,"fontWeight":700}}>{t("settings.changePassword")}</Box>
          <Box component="p" sx={{"color":"var(--mui-palette-text-secondary)","fontSize":14}}>
            Update your account password.
          </Box>
        </Box>

        {error && (
          <Box component="div" sx={{"mb":"24px","p":"16px","borderRadius":"8px","borderColor":"var(--mui-palette-error-main)","borderWidth":1,"backgroundColor":"color-mix(in srgb, var(--mui-palette-error-main) 5%, transparent)","color":"var(--mui-palette-error-main)","fontSize":14}}>
            {error}
          </Box>
        )}
        {success && (
          <Box component="div" sx={{"mb":"24px","p":"16px","borderRadius":"8px","borderColor":"var(--mui-palette-success-main)","borderWidth":1,"backgroundColor":"color-mix(in srgb, var(--mui-palette-success-main) 5%, transparent)","color":"var(--mui-palette-success-main)","fontSize":14}}>
            {success}
          </Box>
        )}

        <Box component="form" onSubmit={handleSubmit} sx={{"& > :not(style) ~ :not(style)":{"marginTop":"16px"}}}>
          <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"8px"}}}>
            <Label htmlFor="current_password">{t("settings.currentPassword")}</Label>
            <Input
              id="current_password"
              type="password"
              required
              value={currentPassword}
              onChange={(e) => setCurrentPassword(e.target.value)}
              sx={{"width":"100%"}}
            />
          </Box>
          <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"8px"}}}>
            <Label htmlFor="new_password">{t("settings.newPassword")}</Label>
            <Input
              id="new_password"
              type="password"
              required
              minLength={6}
              value={newPassword}
              onChange={(e) => setNewPassword(e.target.value)}
              sx={{"width":"100%"}}
            />
          </Box>
          <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"8px"}}}>
            <Label htmlFor="confirm_password">{t("settings.confirmNewPassword")}</Label>
            <Input
              id="confirm_password"
              type="password"
              required
              value={confirmPassword}
              onChange={(e) => setConfirmPassword(e.target.value)}
              sx={{"width":"100%"}}
            />
          </Box>
          <Button type="submit" loading={loading} sx={{"width":"100%"}}>
            {t("settings.changePassword")}
          </Button>
        </Box>

        <Box component="p" sx={{"mt":"24px","fontSize":14,"color":"color-mix(in srgb, var(--mui-palette-text-primary) 70%, transparent)"}}>
          <ArrowLeft style={{"width":"12px","height":"12px","marginRight":"4px","display":"inline"}} />
          {" "}
          <Link href="/settings" sx={{"color":"var(--mui-palette-primary-main)","fontWeight":500,"&:hover":{"textDecoration":"underline"}}}>
            {t("common.back")}
          </Link>
        </Box>
      </Box>
    </Box>
  )
}
