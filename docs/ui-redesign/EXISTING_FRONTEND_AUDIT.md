# Verdant — Existing Frontend Audit

**Date:** 2026-12-07  
**Scope:** Complete inspection of `infosys/frontend/` (`app/`, `components/`, `lib/`, `public/`, `globals.css`, `tailwind.config.ts`, `next.config.js`, `package.json`).

---

## 1. Stack & Configuration Overview

| Layer | Current State | Notes |
| --- | --- | --- |
| Framework | Next.js `14.2.15` (App Router) + React `18.3.1` + TypeScript `^5` | 24 routes compile cleanly |
| Styling | Tailwind CSS `^3.4.14` + CSS custom properties in `app/globals.css` | `tailwind.config.ts` has `darkMode: "class"` and empty `theme.extend` |
| Typography | `Manrope`, `Source_Serif_4`, `JetBrains_Mono` via `next/font/google` in `app/layout.tsx` | Offline Docker builds hit `fonts.googleapis.com` timeout and fall back cleanly |
| Icons & Charts | `lucide-react@^0.454.0`, `echarts` via custom `EChartBox` wrapper | ECharts used for rain/moisture charts and farm pie charts |
| API Client | `lib/api.ts` (`api.get/post/put/patch/del`, `ApiError`) | Reads/writes `verdant_token` in `localStorage`, proxies `/api/v1/[...path]` to FastAPI |
| PWA / Offline | `public/sw.js` (`verdant-shell-v2`), `public/manifest.webmanifest`, `lib/pushNotifications.ts` | Offline shell caching + Web Push `push` & `notificationclick` listeners |
| Linting | No `.eslintrc.json` present | `npm run lint` prompts interactively unless configured |

---

## 2. Existing Pages & Purpose

| Route | File | Purpose |
| --- | --- | --- |
| `/` | `app/page.tsx` | Primary farmer dashboard ("Farm Today"): summary KPIs, SmartDailyBrief, today's irrigation schedules (accept/skip), priority actions, all-fields moisture bars, 120h Rain & Moisture chart, Farm Pie charts |
| `/dashboard` | `app/dashboard/page.tsx` | Redirects/mirrors `/` |
| `/fields` | `app/fields/page.tsx` | Grid of all registered fields with status badge, crop/soil/area, latest moisture, and status reason |
| `/fields/new` | `app/fields/new/page.tsx` | Field registration form (name, location, area, crop, soil, growth stage, optional lat/lng) |
| `/fields/[id]` | `app/fields/[id]/page.tsx` | Complete field workspace: moisture range bar, FAO-56 & ML Schedule Optimizer, 24h ML forecast, 120h weather/moisture chart, Pipe & Motor Hydraulics calculator + motor commands, Soil pH analysis, Next-Best-Crop recommendation, Plant Disease ML detection (image + text), Irrigation event logging, `FieldAlertConfigCard`, field delete |
| `/fields/[id]/edit` | `app/fields/[id]/edit/page.tsx` | Edit field metadata |
| `/readings` | `app/readings/page.tsx` | Manual soil moisture & temperature probe entry + recent reading history per field |
| `/guidance` | `app/guidance/page.tsx` | Farm-wide irrigation guidance overview + daily brief |
| `/weather` | `app/weather/page.tsx` | Per-field current weather conditions, 5-day forecast, and 120h weather history |
| `/reports` | `app/reports/page.tsx` | Water usage analytics, usage trends, ML model status, and daily brief |
| `/chat` | `app/chat/page.tsx` | Dedicated ChatGPT-like conversational assistant ("Ask Verdant") with persistent thread memory, sidebar history, and leaf image disease upload |
| `/alerts` | `app/alerts/page.tsx` | Notification & Alert Centre with severity/status filters, detail drawer/panel, acknowledge & resolve actions, and local EN/HI/KN `COPY` map |
| `/supervisor` | `app/supervisor/page.tsx` | Supervisor workspace: assigned farmers, critical/active unresolved counts, delivery summary, ops queue/provider health, authorized alert history |
| `/settings` | `app/settings/page.tsx` | Profile & preferred language (`en`/`hi`/`kn`/`ta`), browser Web Push subscription management, SMS/Email/Push channel preferences, quiet hours |
| `/settings/diagnostics` | `app/settings/diagnostics/page.tsx` | Raw JSON dump of backend/TimescaleDB health, AI provider diagnostics, and ML model status |
| `/settings/password` | `app/settings/password/page.tsx` | Informational page pointing to Supabase Auth |
| `/login` & `/auth/login` | `app/login/page.tsx` | Split-screen editorial login + dev workspace quick-login (`demo-token`) |
| `/auth/register` | `app/auth/register/page.tsx` | Account registration with preferred language selector |
| `/auth/forgot-password` & `/auth/reset-password` | `app/auth/*` | Recovery guidance pages |
| `/help` | `app/help/page.tsx` | 3-step agronomic quick guide |
| `/offline` | `app/offline/page.tsx` | Offline fallback screen |

---

## 3. Existing API Dependencies

- **Auth & Profile**: `/api/v1/auth/login`, `/api/v1/auth/register`, `/api/v1/auth/me` (`GET`/`PATCH`)
- **Dashboard & Brief**: `/api/v1/dashboard/summary`, `/api/v1/dashboard/fields`, `/api/v1/brief/today`
- **Fields & Sensors**: `/api/v1/fields/`, `/api/v1/fields/{id}`, `/api/v1/sensors/`, `/api/v1/sensors/readings`, `/api/v1/fields/{id}/soil-analyses`
- **Irrigation & Hydraulics**: `/api/v1/irrigation/schedule/today`, `/api/v1/irrigation/schedule/{id}/{action}`, `/api/v1/irrigation/ml/schedule/{id}`, `/api/v1/irrigation/predictions/{id}`, `/api/v1/irrigation/events`, `/api/v1/fields/{id}/hydraulics`, `/api/v1/fields/{id}/motor-command`
- **Weather & Analytics**: `/api/v1/weather/current/{id}`, `/api/v1/weather/forecast/{id}`, `/api/v1/weather/history/{id}?hours=120`, `/api/v1/analytics/water-usage`, `/api/v1/analytics/water-usage/trends`
- **Agronomy, ML & Vision**: `/api/v1/guidance/`, `/api/v1/guidance/{id}`, `/api/v1/agronomy/next-crop/{id}`, `/api/v1/vision/diagnose`, `/api/v1/ml/models/status`
- **AI Chat & Voice**: `/api/v1/conversations/`, `/api/v1/conversations/{id}`, `/api/v1/copilot/chat` (inferred/used by chat & voice), `/api/v1/copilot/diagnostics`
- **Alerts & Notifications (M3)**: `/api/v1/alerts`, `/api/v1/alerts/{id}`, `/api/v1/alerts/{id}/acknowledge`, `/api/v1/alerts/{id}/resolve`, `/api/v1/fields/{id}/alert-config`, `/api/v1/fields/{id}/alerts/evaluate`, `/api/v1/notifications/preferences`, `/api/v1/notifications/push/subscriptions`, `/api/v1/notifications/push/subscribe`, `/api/v1/supervisor/notification-summary`, `/api/v1/ops/notification-health`
- **Ops**: `/api/v1/health/detailed`

---

## 4. Components Worth Retaining

1. **`VerdantLogo.tsx`**: Distinct terraced-leaf SVG emblem and editorial serif wordmark (`#184E3B` / `#7CC49E`).
2. **`EChartBox.tsx`, `RainMoistureChart.tsx`, `FarmPieCharts.tsx`**: Working Apache ECharts wrappers with responsive resize handling and dark-mode awareness.
3. **`SmartDailyBrief.tsx`**: Concise farm-wide brief with collapse/expand and Web Speech TTS `Listen` button.
4. **`MoistureRangeBar.tsx`**: Clean visual target-band indicator (0–100% with highlighted optimal crop target window).
5. **`VoiceAssistant.tsx`**: Working voice Q&A modal/drawer wired to backend copilot and browser speech APIs.
6. **`FieldAlertConfigCard.tsx`**: Complete M3 threshold configuration and manual evaluation UI.
7. **`lib/api.ts` & `lib/pushNotifications.ts` & `public/sw.js`**: Solid API client, Web Push subscription helper, and service worker.

---

## 5. Components & Pages Requiring Redesign

- **Shared Design System Primitives (Missing)**: No shared `PageHeader`, `MetricCard`, `FieldCard`, `StatusBadge`, `Table`, `Dialog`, `Skeleton`, `EmptyState`, `ErrorState`, or `Toast` components exist; pages duplicate raw `v-card` divs and inline `<div className="p-3 ...">` banners.
- **`AppShell.tsx`**: Needs cleaner active states, unread alert badge visibility, better mobile header density at 320px–390px, and language switcher integration.
- **`app/page.tsx` (Home)**: On mobile (`390px` and `320px`), KPI cards stack/collapse awkwardly with empty-looking skeleton boxes when loading, Priority Actions items have inconsistent button alignment (`Open Field` wrapping below on long field names vs inline on shorter names), and 120h charts need better responsive padding.
- **`app/fields/[id]/page.tsx`**: 567-line monolith mixing 8 distinct workflows with inconsistent card spacing, raw `ML Optimizer: · 0 L ()` empty-parenthesis formatting bug when `recommended_liters` is 0 or reason is empty, and long horizontal forms that crowd smaller screens.
- **`app/fields/page.tsx` & `app/fields/new/page.tsx` & `app/fields/[id]/edit/page.tsx`**: Minimalist unstyled forms (`edit` lacks field labels completely, only placeholders!), no search/filter on `/fields`, and no `MoistureRangeBar` in `/fields` cards.
- **`app/readings/page.tsx`**: Basic form + flat list; lacks visual moisture status feedback, quick preset chips, or error handling on submit.
- **`app/weather/page.tsx`**: 5-day forecast renders as plain stacked grey boxes (`2026-12-06 / 23.8°C / Clouds · 0% rain`) with no weather icons, rain probability highlight, or clean horizontal forecast strip.
- **`app/settings/diagnostics/page.tsx`**: Dumps raw `JSON.stringify(...)` to the screen instead of readable service status cards.
- **`app/help/page.tsx` & `app/settings/password/page.tsx`**: Bare placeholder paragraphs.

---

## 6. Broken Interactions, Inconsistencies & Technical Risks

1. **i18n Fragmentation**: Only `alerts/page.tsx` has a local `COPY` dictionary (`en`/`hi`/`kn`). Every other page has hardcoded English strings despite `preferred_language` existing in user settings and registration.
2. **Inconsistent Button Alignment & Overflow**: Observed in mobile screenshots — `Priority Actions` cards wrap `"Open Field"` onto a new line for long field names while keeping it right-aligned for short names; `320px` viewports risk horizontal clipping on `grid-cols-2` forms and header action rows.
3. **Formatting Glitch in ML Optimizer Banner**: Observed `"ML Optimizer: · 0 L ()"` when optional fields/reasons are empty.
4. **Silent `.catch(() => {})` Failures**: Several pages (`fields/page.tsx`, `readings/page.tsx`, `fields/[id]/edit/page.tsx`) swallow API errors silently instead of showing an `ErrorState` with a Retry action.
5. **Missing ESLint Config**: Running `npm run lint` fails/prompts interactively without `.eslintrc.json`.
6. **Raw JSON & Placeholder Pages**: `/settings/diagnostics` shows `JSON.stringify()`, and `/fields/[id]/edit` omits `<label>` tags (accessibility risk).
7. **Unverified Empty/Error States**: Most pages show plain text `"Loading..."` instead of structured skeletons, and lack guided empty states with primary CTAs.
