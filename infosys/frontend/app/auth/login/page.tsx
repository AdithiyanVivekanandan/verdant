"use client"

import Box from "@mui/material/Box"
import { useEffect, useState } from "react"
import { useTranslation } from "react-i18next"
import { useRouter } from "next/navigation"
import Link from "@/components/ui/link"
import {
  Mail,
  Lock,
  Eye,
  EyeOff,
  Droplets,
  Cpu,
  BarChart3,
  CalendarCheck2,
  Sparkles,
  ArrowRight,
  ShieldCheck,
} from "lucide-react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { createBrowserSupabaseClient } from "@/lib/supabase/client"

export const dynamic = "force-dynamic"

export default function Login() {
  const { t } = useTranslation()
  const router = useRouter()
  const [searchParams, setSearchParams] = useState<URLSearchParams>(new URLSearchParams())
  useEffect(() => {
    setSearchParams(new URLSearchParams(window.location.search))
  }, [])
  const redirectTo = searchParams.get("redirectTo") || "/dashboard"
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState("")
  const [email, setEmail] = useState("")
  const [password, setPassword] = useState("")
  const [showPassword, setShowPassword] = useState(false)
  const supabase = createBrowserSupabaseClient()

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setError("")
    setLoading(true)
    try {
      const { data, error: supabaseError } = await supabase.auth.signInWithPassword({
        email,
        password,
      })
      if (supabaseError) throw supabaseError
      router.push(redirectTo)
    } catch (err: any) {
      setError(err.message || t("auth.invalidCredentials"))
    } finally {
      setLoading(false)
    }
  }

  const handleFillDemo = () => {
    setEmail("demo@verdant.farm")
    setPassword("DemoFarmer123!")
    setError("")
  }

  const handleGoogleSignIn = async () => {
    setLoading(true)
    try {
      const { error: supabaseError } = await supabase.auth.signInWithOAuth({
        provider: "google",
        options: {
          redirectTo: `${window.location.origin}/auth/callback?next=${encodeURIComponent(redirectTo)}`,
        },
      })
      if (supabaseError) throw supabaseError
    } catch (err: any) {
      setError(err.message || t("auth.invalidCredentials"))
      setLoading(false)
    }
  }

  return (
    <Box
      component="div"
      sx={{
        position: "relative",
        minHeight: "100vh",
        display: "flex",
        alignItems: "center",
        justifyContent: "center",
        overflow: "hidden",
        backgroundColor: "var(--mui-palette-background-default)",
        px: { xs: 2, sm: 3, lg: 6 },
        py: { xs: 4, lg: 6 },
      }}
    >
      {/* Ambient glowing green/emerald mesh background FX */}
      <Box
        component="div"
        sx={{
          position: "absolute",
          top: "-15%",
          left: "-10%",
          width: "600px",
          height: "600px",
          borderRadius: "50%",
          background: "radial-gradient(circle, rgba(56, 107, 85, 0.28) 0%, rgba(67, 134, 106, 0.08) 55%, transparent 75%)",
          filter: "blur(60px)",
          pointerEvents: "none",
          zIndex: 0,
        }}
      />
      <Box
        component="div"
        sx={{
          position: "absolute",
          bottom: "-20%",
          right: "-10%",
          width: "700px",
          height: "700px",
          borderRadius: "50%",
          background: "radial-gradient(circle, rgba(139, 189, 163, 0.22) 0%, rgba(56, 107, 85, 0.08) 60%, transparent 80%)",
          filter: "blur(70px)",
          pointerEvents: "none",
          zIndex: 0,
        }}
      />

      <Box
        component="div"
        sx={{
          position: "relative",
          zIndex: 1,
          width: "100%",
          maxWidth: "1200px",
          display: "flex",
          flexDirection: { xs: "column", lg: "row" },
          alignItems: "center",
          justifyContent: "space-between",
          gap: { xs: 4, lg: 8 },
        }}
      >
        {/* Left column: Customer-Facing Showcase */}
        <Box
          component="div"
          sx={{
            flex: "1 1 50%",
            maxWidth: { lg: "540px" },
            display: "flex",
            flexDirection: "column",
            gap: 3,
          }}
        >
          <Box component="div" sx={{ display: "flex", alignItems: "center", gap: 1.5 }}>
            <Box
              component="div"
              sx={{
                width: 48,
                height: 48,
                borderRadius: "12px",
                backgroundColor: "var(--mui-palette-primary-main)",
                display: "flex",
                alignItems: "center",
                justifyContent: "center",
                boxShadow: "0 10px 25px -5px rgba(56, 107, 85, 0.4)",
              }}
            >
              <Droplets style={{ width: 28, height: 28, color: "white" }} />
            </Box>
            <Box component="div">
              <Box component="span" sx={{ fontSize: 26, fontWeight: 800, letterSpacing: "-0.03em", color: "var(--mui-palette-text-primary)" }}>
                {t("common.appName")}
              </Box>
              <Box component="span" sx={{ ml: 1, px: 1, py: 0.25, borderRadius: "6px", bgcolor: "rgba(56, 107, 85, 0.12)", color: "var(--mui-palette-primary-main)", fontSize: 11, fontWeight: 700, textTransform: "uppercase" }}>
                Agronomic AI
              </Box>
            </Box>
          </Box>

          <Box component="div">
            <Box
              component="h1"
              sx={{
                fontSize: { xs: 28, sm: 36, lg: 42 },
                fontWeight: 800,
                lineHeight: 1.15,
                letterSpacing: "-0.03em",
                color: "var(--mui-palette-text-primary)",
              }}
            >
              Explainable irrigation intelligence for precision farming.
            </Box>
            <Box
              component="p"
              sx={{
                mt: 2,
                fontSize: { xs: 15, sm: 16 },
                color: "var(--mui-palette-text-secondary)",
                lineHeight: 1.6,
              }}
            >
              Combines real-time IoT soil telemetry, FAO-56 water-balance physics, and machine-learned moisture horizon models to tell you exactly when, where, and how much to irrigate.
            </Box>
          </Box>

          {/* Value props tiles */}
          <Box component="div" sx={{ display: "grid", gap: 2, gridTemplateColumns: { xs: "1fr", sm: "repeat(3, 1fr)" }, mt: 1 }}>
            <Box
              component="div"
              sx={{
                p: 2,
                borderRadius: "12px",
                backgroundColor: "rgba(255, 255, 255, 0.55)",
                backdropFilter: "blur(12px)",
                border: "1px solid rgba(56, 107, 85, 0.15)",
                display: "flex",
                flexDirection: "column",
                gap: 0.75,
              }}
            >
              <Cpu style={{ width: 22, height: 22, color: "var(--mui-palette-primary-main)" }} />
              <Box component="strong" sx={{ fontSize: 14, fontWeight: 700 }}>IoT Telemetry</Box>
              <Box component="span" sx={{ fontSize: 12, color: "var(--mui-palette-text-secondary)", lineHeight: 1.4 }}>
                Sub-hourly soil moisture and multi-depth probe tracking.
              </Box>
            </Box>

            <Box
              component="div"
              sx={{
                p: 2,
                borderRadius: "12px",
                backgroundColor: "rgba(255, 255, 255, 0.55)",
                backdropFilter: "blur(12px)",
                border: "1px solid rgba(56, 107, 85, 0.15)",
                display: "flex",
                flexDirection: "column",
                gap: 0.75,
              }}
            >
              <BarChart3 style={{ width: 22, height: 22, color: "var(--mui-palette-primary-main)" }} />
              <Box component="strong" sx={{ fontSize: 14, fontWeight: 700 }}>FAO-56 Engine</Box>
              <Box component="span" sx={{ fontSize: 12, color: "var(--mui-palette-text-secondary)", lineHeight: 1.4 }}>
                Penman-Monteith ET0, root zone depletion & USDA rainfall.
              </Box>
            </Box>

            <Box
              component="div"
              sx={{
                p: 2,
                borderRadius: "12px",
                backgroundColor: "rgba(255, 255, 255, 0.55)",
                backdropFilter: "blur(12px)",
                border: "1px solid rgba(56, 107, 85, 0.15)",
                display: "flex",
                flexDirection: "column",
                gap: 0.75,
              }}
            >
              <CalendarCheck2 style={{ width: 22, height: 22, color: "var(--mui-palette-primary-main)" }} />
              <Box component="strong" sx={{ fontSize: 14, fontWeight: 700 }}>Smart Schedule</Box>
              <Box component="span" sx={{ fontSize: 12, color: "var(--mui-palette-text-secondary)", lineHeight: 1.4 }}>
                Per-field automated volume, timing, and valve durations.
              </Box>
            </Box>
          </Box>
        </Box>

        {/* Right column: Glassmorphism Login Card */}
        <Box
          component="div"
          sx={{
            flex: "1 1 45%",
            width: "100%",
            maxWidth: { xs: "100%", sm: "460px" },
          }}
        >
          <Card
            sx={{
              p: { xs: 3, sm: 4 },
              borderRadius: "20px",
              backgroundColor: "rgba(255, 255, 255, 0.75)",
              backdropFilter: "blur(20px)",
              boxShadow: "0 20px 40px -15px rgba(37, 43, 41, 0.12), 0 0 0 1px rgba(56, 107, 85, 0.14)",
              transition: "transform 200ms ease, box-shadow 200ms ease",
            }}
          >
            <CardHeader sx={{ px: 0, pt: 0, pb: 2 }}>
              <Box component="div" sx={{ display: "flex", alignItems: "center", justifyContent: "space-between" }}>
                <CardTitle sx={{ fontSize: 22, fontWeight: 750, letterSpacing: "-0.02em" }}>
                  {t("auth.loginTitle")}
                </CardTitle>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={handleFillDemo}
                  type="button"
                  sx={{
                    fontSize: 12,
                    fontWeight: 650,
                    borderColor: "rgba(56, 107, 85, 0.3)",
                    color: "var(--mui-palette-primary-main)",
                    backgroundColor: "rgba(56, 107, 85, 0.06)",
                    "&:hover": {
                      backgroundColor: "rgba(56, 107, 85, 0.12)",
                    },
                  }}
                >
                  <Sparkles style={{ width: 14, height: 14, marginRight: 6 }} />
                  Fill Demo Account
                </Button>
              </Box>
              <Box component="p" sx={{ color: "var(--mui-palette-text-secondary)", fontSize: 14, mt: 0.5 }}>
                {t("auth.loginSubtitle")}
              </Box>
            </CardHeader>

            <CardContent sx={{ px: 0, pb: 0, "& > :not(style) ~ :not(style)": { mt: 2 } }}>
              {error && (
                <Box
                  component="div"
                  sx={{
                    p: 1.5,
                    borderRadius: "8px",
                    borderColor: "var(--mui-palette-error-main)",
                    borderWidth: 1,
                    borderStyle: "solid",
                    backgroundColor: "color-mix(in srgb, var(--mui-palette-error-main) 8%, transparent)",
                    color: "var(--mui-palette-error-main)",
                    fontSize: 13,
                    fontWeight: 500,
                  }}
                >
                  {error}
                </Box>
              )}

              <Box component="form" onSubmit={handleSubmit} sx={{ "& > :not(style) ~ :not(style)": { mt: 2 } }}>
                <Box component="div" sx={{ "& > :not(style) ~ :not(style)": { mt: 0.75 } }}>
                  <Label htmlFor="email" sx={{ fontSize: 13, fontWeight: 600 }}>{t("common.email")}</Label>
                  <Box component="div" sx={{ position: "relative" }}>
                    <Input
                      id="email"
                      type="email"
                      required
                      value={email}
                      onChange={(e) => setEmail(e.target.value)}
                      placeholder="farmer@verdant.farm"
                      sx={{ width: "100%", borderRadius: "10px", pl: "38px" }}
                    />
                    <Mail style={{ position: "absolute", left: 12, top: "50%", transform: "translateY(-50%)", width: 16, height: 16, color: "var(--mui-palette-text-secondary)" }} />
                  </Box>
                </Box>

                <Box component="div" sx={{ "& > :not(style) ~ :not(style)": { mt: 0.75 } }}>
                  <Box component="div" sx={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
                    <Label htmlFor="password" sx={{ fontSize: 13, fontWeight: 600 }}>{t("common.password")}</Label>
                    <Link href="/auth/forgot-password" sx={{ color: "var(--mui-palette-primary-main)", fontSize: 12, fontWeight: 600, "&:hover": { textDecoration: "underline" } }}>
                      {t("auth.forgotPassword")}
                    </Link>
                  </Box>
                  <Box component="div" sx={{ position: "relative" }}>
                    <Input
                      id="password"
                      type={showPassword ? "text" : "password"}
                      required
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      sx={{ width: "100%", borderRadius: "10px", pl: "38px", pr: "40px" }}
                    />
                    <Lock style={{ position: "absolute", left: 12, top: "50%", transform: "translateY(-50%)", width: 16, height: 16, color: "var(--mui-palette-text-secondary)" }} />
                    <Box
                      component="button"
                      type="button"
                      onClick={() => setShowPassword(!showPassword)}
                      sx={{
                        position: "absolute",
                        right: 12,
                        top: "50%",
                        transform: "translateY(-50%)",
                        border: 0,
                        background: "transparent",
                        cursor: "pointer",
                        color: "var(--mui-palette-text-secondary)",
                        "&:hover": { color: "var(--mui-palette-text-primary)" },
                      }}
                      aria-label="Toggle password visibility"
                    >
                      {showPassword ? <EyeOff style={{ width: 16, height: 16 }} /> : <Eye style={{ width: 16, height: 16 }} />}
                    </Box>
                  </Box>
                </Box>

                <Button
                  type="submit"
                  loading={loading}
                  sx={{
                    width: "100%",
                    mt: 1,
                    height: 44,
                    borderRadius: "10px",
                    fontWeight: 700,
                    boxShadow: "0 6px 20px -4px rgba(56, 107, 85, 0.4)",
                  }}
                >
                  {t("auth.login")}
                </Button>
              </Box>

              <Box component="div" sx={{ position: "relative", my: 2 }}>
                <Box component="div" sx={{ position: "absolute", inset: 0, display: "flex", alignItems: "center" }}>
                  <Box component="span" sx={{ width: "100%", borderWidth: 1, borderColor: "var(--mui-palette-divider)" }} />
                </Box>
                <Box component="div" sx={{ position: "relative", display: "flex", justifyContent: "center", fontSize: 11, textTransform: "uppercase" }}>
                  <Box component="span" sx={{ backgroundColor: "rgba(255, 255, 255, 0.8)", px: 1, color: "var(--mui-palette-text-secondary)", fontWeight: 600 }}>
                    {t("auth.dividerOr")}
                  </Box>
                </Box>
              </Box>

              <Button
                variant="outline"
                onClick={handleGoogleSignIn}
                loading={loading}
                sx={{
                  width: "100%",
                  height: 42,
                  borderRadius: "10px",
                  fontWeight: 600,
                  borderColor: "var(--mui-palette-divider)",
                }}
              >
                {t("auth.googleSignIn")}
              </Button>

              <Box component="div" sx={{ textAlign: "center", pt: 1.5, fontSize: 13, color: "var(--mui-palette-text-secondary)" }}>
                {t("auth.dontHaveAccount")}{" "}
                <Link href="/auth/register" sx={{ color: "var(--mui-palette-primary-main)", fontWeight: 700, "&:hover": { textDecoration: "underline" } }}>
                  {t("auth.registerLink")}
                </Link>
              </Box>
            </CardContent>
          </Card>
        </Box>
      </Box>
    </Box>
  )
}
