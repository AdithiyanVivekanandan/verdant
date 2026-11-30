"use client"

import { AppRouterCacheProvider } from "@mui/material-nextjs/v13-appRouter"
import CssBaseline from "@mui/material/CssBaseline"
import { createTheme, ThemeProvider } from "@mui/material/styles"
import { useEffect, useMemo, useState } from "react"

function buildTheme(mode: "light" | "dark") {
  return createTheme({
    cssVariables: true,
    breakpoints: { values: { xs: 0, sm: 600, md: 768, lg: 1280, xl: 1536 } },
    palette: {
      mode,
      primary: mode === "light"
        ? { main: "#386B55", dark: "#294F40", light: "#E5EEE9", contrastText: "#FFFFFF" }
        : { main: "#8BBDA3", dark: "#A8D2B9", light: "#2D463B", contrastText: "#17271F" },
      secondary: mode === "light"
        ? { main: "#647F9B", dark: "#4C657E", light: "#E8EEF3", contrastText: "#FFFFFF" }
        : { main: "#A2BCD3", dark: "#C1D2E2", light: "#344656", contrastText: "#1B2731" },
      success: mode === "light" ? { main: "#43866A", dark: "#2E684E", light: "#E3F0E8" } : { main: "#83B99B", dark: "#A8D3B9", light: "#2A4637" },
      warning: mode === "light" ? { main: "#A66F24", dark: "#855516", light: "#F6EBDD" } : { main: "#E0B36F", dark: "#F0CA93", light: "#4C3B26" },
      error: mode === "light" ? { main: "#C65B4E", dark: "#A74439", light: "#F7E7E4" } : { main: "#E58C80", dark: "#F0AA9F", light: "#4B302D" },
      info: mode === "light" ? { main: "#5485B4", dark: "#3F6E9A", light: "#E5EFF7" } : { main: "#8DB6DB", dark: "#B2D0E8", light: "#2D4255" },
      background: mode === "light" ? { default: "#F5F5F2", paper: "#FFFFFF" } : { default: "#171B19", paper: "#222825" },
      text: mode === "light" ? { primary: "#252B29", secondary: "#707873" } : { primary: "#E7ECE9", secondary: "#AAB4AF" },
      divider: mode === "light" ? "#E6E7E2" : "#3A423D",
      action: mode === "light"
        ? { hover: "rgba(37, 43, 41, 0.045)", selected: "rgba(56, 107, 85, 0.10)" }
        : { hover: "rgba(231, 236, 233, 0.07)", selected: "rgba(139, 189, 163, 0.16)" },
    },
    shape: { borderRadius: 14 },
    typography: {
      fontFamily: 'var(--font-sans, system-ui), system-ui, sans-serif',
      h1: {
        fontFamily: 'var(--font-display, Georgia), Georgia, "Times New Roman", serif',
        fontSize: "1.5rem",
        lineHeight: 1.3,
        fontWeight: 700,
        letterSpacing: "-0.02em",
      },
      h2: { fontSize: "1.125rem", lineHeight: 1.4, fontWeight: 650 },
      h3: { fontSize: "1rem", lineHeight: 1.4, fontWeight: 650 },
      h4: { fontSize: "0.9375rem", lineHeight: 1.45, fontWeight: 650 },
      body1: { fontSize: "0.9375rem", lineHeight: 1.5 },
      body2: { fontSize: "0.875rem", lineHeight: 1.5 },
      button: { textTransform: "none", fontWeight: 600, fontSize: "0.875rem" },
    },
    components: {
      MuiCssBaseline: { styleOverrides: { body: { backgroundColor: mode === "light" ? "#F5F5F2" : "#171B19" } } },
      MuiCard: { styleOverrides: { root: { border: "1px solid var(--mui-palette-divider)", boxShadow: mode === "light" ? "0 1px 3px rgba(37, 43, 41, .045)" : "0 1px 3px rgba(0, 0, 0, .18)", transition: "box-shadow 180ms ease, border-color 180ms ease" } } },
      MuiButton: { defaultProps: { disableElevation: true }, styleOverrides: { root: { minHeight: 44, borderRadius: 10, paddingInline: 16 } } },
      MuiIconButton: { styleOverrides: { root: { minWidth: 44, minHeight: 44 } } },
      MuiTextField: { defaultProps: { size: "medium" } },
      MuiOutlinedInput: { styleOverrides: { root: { borderRadius: 10, minHeight: 46 } } },
      MuiChip: { styleOverrides: { root: { borderRadius: 8, fontWeight: 600 } } },
      MuiTableCell: { styleOverrides: { head: { fontWeight: 700 } } },
      MuiBottomNavigationAction: { styleOverrides: { root: { minWidth: 0, minHeight: 60, padding: "6px 4px", "&.Mui-selected": { color: "var(--mui-palette-primary-dark)" } } } },
    },
  })
}

export function MuiProvider({ children }: { children: React.ReactNode }) {
  const [mode, setMode] = useState<"light" | "dark">("light")
  useEffect(() => {
    const root = document.documentElement
    const update = () => setMode(root.classList.contains("dark") ? "dark" : "light")
    update()
    const observer = new MutationObserver(update)
    observer.observe(root, { attributes: true, attributeFilter: ["class"] })
    return () => observer.disconnect()
  }, [])
  const theme = useMemo(() => buildTheme(mode), [mode])
  return (
    <AppRouterCacheProvider>
      <ThemeProvider theme={theme}>
        <CssBaseline />
        {children}
      </ThemeProvider>
    </AppRouterCacheProvider>
  )
}
