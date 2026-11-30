"use client"

import Box from "@mui/material/Box"
import { useState, useEffect } from "react"
import { useTranslation } from "react-i18next"
import { useRouter } from "next/navigation"
import Link from "@/components/ui/link"
import { Lock, ArrowLeft } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { createBrowserSupabaseClient } from "@/lib/supabase/client"

export const dynamic = "force-dynamic"

export default function ResetPassword() {
  const { t } = useTranslation()
  const router = useRouter()
  const [searchParams, setSearchParams] = useState<URLSearchParams>(new URLSearchParams())
  useEffect(() => {
    setSearchParams(new URLSearchParams(window.location.search))
  }, [])
  const code = searchParams.get("code")
  const next = searchParams.get("next") ?? "/dashboard"
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState("")
  const [success, setSuccess] = useState("")
  const [password, setPassword] = useState("")
  const supabase = createBrowserSupabaseClient()

  useEffect(() => {
    if (!code) {
      setError(t("auth.invalidResetLink"))
    }
  }, [code])

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setError("")
    setSuccess("")
    setLoading(true)
    try {
      const { error: supabaseError } = await supabase.auth.updateUser({
        password,
      })
      if (supabaseError) throw supabaseError
      setSuccess(t("auth.loginSuccess"))
      setTimeout(() => {
        router.push(`/auth/login?next=${encodeURIComponent(next)}`)
      }, 1500)
    } catch (err: any) {
      setError(err.message || t("errors.somethingWentWrong"))
    } finally {
      setLoading(false)
    }
  }

  if (!code) {
    return (
      <Box component="div" sx={{"display":"flex","minHeight":"100vh","alignItems":"center","justifyContent":"center","backgroundColor":"var(--mui-palette-background-default)","px":"16px"}}>
        <Box component="div" sx={{"width":"100%"}}>
          <Card sx={{"mx":"auto","p":"32px"}}>
            <CardContent>
              <CardTitle>{t("auth.invalidResetLink")}</CardTitle>
              <Box component="p" sx={{"color":"var(--mui-palette-text-secondary)","fontSize":14,"mt":"8px"}}>
                Please use the reset link sent to your email.
              </Box>
              <Button
                variant="outline"
                asChild
                sx={{"mt":"24px"}}
                onClick={() => {}}
              >
                <Link href="/auth/login">{t("auth.loginLink")}</Link>
              </Button>
            </CardContent>
          </Card>
        </Box>
      </Box>
    )
  }

  return (
    <Box component="div" sx={{"display":"flex","minHeight":"100vh","alignItems":"center","justifyContent":"center","backgroundColor":"var(--mui-palette-background-default)","px":"16px"}}>
      <Box component="div" sx={{"width":"100%"}}>
        <Box component="div" sx={{"display":"flex","flexDirection":"column","alignItems":"center","gap":"8px","mb":"32px"}}>
          <Box component="div" sx={{"borderRadius":"6px","backgroundColor":"var(--mui-palette-primary-main)","p":"12px"}}>
            <Lock style={{"width":"32px","height":"32px","color":"var(--mui-palette-primary-contrastText)"}} />
          </Box>
          <Box component="h1" sx={{"fontSize":24,"fontWeight":700}}>{t("auth.resetPassword")}</Box>
          <Box component="p" sx={{"color":"var(--mui-palette-text-secondary)","fontSize":14}}>
            Enter your new password below.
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

        {!success && (
          <Box component="form" onSubmit={handleSubmit} sx={{"& > :not(style) ~ :not(style)":{"marginTop":"16px"}}}>
            <Box component="div" sx={{"& > :not(style) ~ :not(style)":{"marginTop":"8px"}}}>
              <Label htmlFor="password">{t("auth.newPassword")}</Label>
              <Input
                id="password"
                type="password"
                required
                minLength={6}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                sx={{"width":"100%"}}
              />
            </Box>
            <Button type="submit" loading={loading} sx={{"width":"100%"}}>
              {t("auth.resetPassword")}
            </Button>
          </Box>
        )}

        <Box component="p" sx={{"mt":"24px","fontSize":14,"color":"color-mix(in srgb, var(--mui-palette-text-primary) 70%, transparent)"}}>
          <ArrowLeft style={{"width":"12px","height":"12px","marginRight":"4px","display":"inline"}} />
          {" "}
          <Link href="/auth/login" sx={{"color":"var(--mui-palette-primary-main)","fontWeight":500,"&:hover":{"textDecoration":"underline"}}}>
            {t("auth.alreadyHaveAccount")}
          </Link>
        </Box>
      </Box>
    </Box>
  )
}
