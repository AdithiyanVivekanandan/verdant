import type { Metadata, Viewport } from "next"
import localFont from "next/font/local"
import "./globals.css"
import { Providers } from "@/components/Providers"

const manrope = localFont({
  src: "./fonts/manrope.woff2",
  weight: "200 800",
  variable: "--font-sans",
  display: "swap",
})

const sourceSerif = localFont({
  src: "./fonts/sourceserif4.woff2",
  weight: "200 900",
  variable: "--font-serif",
  display: "swap",
})

const jetbrainsMono = localFont({
  src: "./fonts/jetbrainsmono.woff2",
  weight: "100 800",
  variable: "--font-mono",
  display: "swap",
})

export const metadata: Metadata = {
  title: "Verdant — Farming Intelligence",
  description: "Explainable irrigation scheduling, soil pH, crop growth stage, and AI agronomy for smallholder farmers",
  manifest: "/manifest.webmanifest",
  icons: {
    icon: "/favicon.svg",
    apple: "/apple-touch-icon.png",
  },
}

export const viewport: Viewport = {
  themeColor: "#184E3B",
  width: "device-width",
  initialScale: 1,
}

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html
      lang="en"
      suppressHydrationWarning
      className={`${manrope.variable} ${sourceSerif.variable} ${jetbrainsMono.variable}`}
    >
      <body className="min-h-screen bg-[var(--bg-page)] text-[var(--text-primary)] antialiased">
        <Providers>{children}</Providers>
      </body>
    </html>
  )
}
