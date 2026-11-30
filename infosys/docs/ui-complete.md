# Verdant — Complete UI Reference

**Product:** Verdant — Smart Irrigation System for Predictive Water Management and Crop Optimization
**Primary user:** Farmers in India
**Design direction:** Botanical / Earth / Instrument — calm, professional, trustworthy, minimal
**Status:** Implemented in `frontend/` (Next.js 14 App Router + TypeScript + Tailwind)
**Source of truth for tokens:** `docs/design-system.md`, `frontend/app/globals.css`, `frontend/tailwind.config.ts`

---

## 1. Theme & visual identity

### Design principles

- Botanical / Earth / Instrument aesthetic — agriculture-specific, not generic SaaS.
- Calm, professional, trustworthy, minimal, contemporary.
- Explicitly avoided: generic SaaS look, excessive gradients, glassmorphism, random illustrations, oversized heroes, overly rounded cards, decorative charts, unnecessary animation, fake AI badges, excessive dashboard metrics.

### Theme modes

- **Light** (Botanical / Earth, default) and **Dark** (deliberately designed, not inverted).
- Class-based dark mode (`darkMode: ["class"]` in Tailwind); `.dark` on `<html>`.
- Theme resolution: inline script in `app/layout.tsx` reads `localStorage.theme` (`light` | `dark` | `system`-ish; if unset, falls back to `prefers-color-scheme`). The top bar toggle flips the class and persists `localStorage.theme`. Settings page offers **System / Light / Dark** preference, persisted to profile (`theme_preference`) and applied live.
- `color-scheme: light` / `dark` declared in CSS.
- `::selection` uses primary at 25% alpha.
- Smooth scrolling (`html { scroll-behavior: smooth }`).
- Tabular numerals everywhere (`font-variant-numeric: tabular-nums` on body, inputs, tabular-nums on metric values) — important for moisture %, temperatures, litres.

### Colour tokens (exact, as implemented in `globals.css`)

Light theme (RGB triplets → Tailwind `rgb(var(--token) / <alpha-value>)`):

| CSS var | Hex | Role |
|---|---|---|
| `--background` | `#F6F5EF` | Canvas — page background |
| `--foreground` | `#333D36` | Primary text |
| `--surface` | `#FFFFFF` | Cards, elevated surfaces |
| `--surface-foreground` | `#333D36` | Text on surface |
| `--card` / `--popover` | `#FFFFFF` | Card/popover backgrounds |
| `--card-foreground` / `--popover-foreground` | `#333D36` | Text on cards |
| `--primary` | `#183D32` | Primary forest — buttons, active nav, brand, links |
| `--primary-foreground` | `#FFFFFF` | Text on primary |
| `--secondary` | `#285C45` | Canopy — active nav background, secondary actions |
| `--secondary-foreground` | `#FFFFFF` | Text on secondary |
| `--muted` | `#E9EAE1` | Border colour reused as muted bg |
| `--muted-foreground` | `#778078` | Helper/caption text |
| `--accent` | `#B8C9A8` | Leaf — light accents, hover fills |
| `--accent-foreground` | `#333D36` | Text on accent |
| `--destructive` | `#B64B40` | Critical — errors, destructive actions |
| `--destructive-foreground` | `#FFFFFF` | Text on destructive |
| `--caution` | `#C18A36` | Warnings, low moisture |
| `--caution-foreground` | `#FFFFFF` | Text on caution |
| `--healthy` | `#3D805B` | Success, healthy moisture |
| `--healthy-foreground` | `#FFFFFF` | Text on healthy |
| `--info` | `#497DA0` | Info, stale data |
| `--info-foreground` | `#FFFFFF` | Text on info |
| `--border` / `--input` | `#E9EAE1` | Borders, input strokes |
| `--ring` | `#183D32` | Focus ring |

Design-system doc additionally names `--color-sage` `#739477` (secondary accents) — present in docs, aliased by `--secondary` in code.

Dark theme (not inverted):

| CSS var | Hex | Role |
|---|---|---|
| `--background` | `#151D19` | Page background |
| `--foreground` | `#E8EEE8` | Primary text |
| `--surface` | `#1E2923` | Elevated surface |
| `--card` / `--popover` | `#1E2923` | Cards/popovers |
| `--primary` | `#8EAE91` | Primary green (foreground `#151D19`) |
| `--secondary` | `#285C45` | Canopy (foreground `#FFFFFF`) |
| `--muted` | `#26342C` | Secondary surface |
| `--muted-foreground` | `#A5B1A7` | Secondary text |
| `--accent` | `#B8C9A8` | Leaf (foreground `#151D19`) |
| `--destructive` | `#D67A6E` | Critical |
| `--caution` | `#E0A55A` | Caution |
| `--healthy` | `#6FB083` | Healthy |
| `--info` | `#7FA3C0` | Info |
| `--border` / `--input` | `#35443A` | Borders |
| `--ring` | `#8EAE91` | Focus ring |

### Typography

| Language | Font |
|---|---|
| English | Inter (loaded via `next/font/google`, `--font-sans`). Design system allows Manrope or Inter; implementation ships Inter. |
| Hindi | Noto Sans Devanagari (specified; not separately loaded via next/font — falls back through system stack) |
| Kannada | Noto Sans Kannada (specified; same caveat) |
| Tamil | Noto Sans Tamil (prepared; selectable in Settings UI, translations exist) |

- Weights: 400 / 500 / 600 / 700.
- Sizes: h1 ~ `text-2xl` bold tracking-tight; section titles `text-lg` semibold; body `text-sm`; captions `text-xs`.
- Line height 1.4–1.6 for body.
- Tabular numerals for all measurements.
- Language name labels: English / हिन्दी / ಕನ್ನಡ / தமிழ்.

### Spacing (4px scale, Tailwind `spacing` override)

`1`=4px, `2`=8px, `3`=12px, `4`=16px, `5`=20px, `6`=24px, `8`=32px, `10`=40px. Page horizontal padding: `px-4 sm:px-6 lg:px-8`. Page vertical: `py-6`.

### Border radius

`sm`=6px (badges, chips), `md`=8px (buttons, inputs), `lg`=12px (cards, large containers), `full`=9999px (pills, avatars, icon buttons). Implemented as Tailwind `rounded-sm/md/lg/full` mapped to CSS vars.

### Shadows (restrained only)

`shadow-sm` = `0 1px 2px rgba(0,0,0,.04)` · `shadow-md` = `0 4px 6px rgba(0,0,0,.06)` · `shadow-lg` = `0 10px 15px rgba(0,0,0,.08)`. Cards default to `shadow-sm`.

### Breakpoints

| Name | Width | Behaviour |
|---|---|---|
| Mobile | `<640px` | Single column; bottom nav (72px fixed); sidebar hidden |
| Tablet | `640–1023px` | Grid `sm:grid-cols-2`; sidebar still hidden; top bar condensed |
| Desktop | `≥1024px (lg)` | Persistent sidebar 248px (collapsible to 76px); top bar 64px sticky; content grids at 3 cols |
| Wide | `≥1440px` | Content max width ~1360px (`PageContainer max-w-[1360px]`, container 2xl 1360px) |

### Component sizing

- Input / Select / Button: `h-11` (44px) minimum touch target; Button `sm` = `h-9`, `lg` = `h-12`, `icon` = `h-11 w-11`.
- Top bar: `h-16` (64px), sticky, `z-30`.
- Sidebar: 248px expanded / 76px collapsed, `sticky top-0 h-screen`, `hidden lg:flex`.
- Mobile bottom nav: `min-h-[3.5rem]` rows within safe-area-padded fixed bar, `lg:hidden`, z-40; "More" sheet z-50.
- Focus ring: 2px `--ring` colour with 2px offset on all interactive elements (`focus-visible:ring-2 ring-ring ring-offset-2`).
- Confirmation/delete dialogs use `role="alertdialog" aria-modal="true"`; forms use labelled inputs; skip-to-content link on app shell.

---

## 2. Icons & imagery

- **Lucide React** icons throughout (`lucide-react`). No illustrations, no photography, no decorative imagery.
- Brand mark: custom leaf-in-pot SVG ("LeafMark") in primary-coloured rounded square (`rounded-md bg-primary`, `text-primary-foreground`), used in sidebar, top bar (mobile only), login/register header.
- Charts: **Recharts** (`ResponsiveLineChart`, water-usage charts). No chartjunk; threshold bands; tabular numbers.
- Illustrations/Empty states: single muted icon inside dashed-border container.

---

## 3. Component library (`frontend/components/ui/`)

All primitives are custom "Verdant-customised" — not default shadcn. Each uses the CSS-var tokens above.

| Component | File | Variants / props |
|---|---|---|
| Button | `ui/button.tsx` | Variants: `default` (primary forest), `destructive`, `outline` (border-input bg-background hover accent), `secondary` (canopy), `ghost`, `link` (primary underline), `caution`, `healthy`, `info`. Sizes: `default` h-11, `sm` h-9, `lg` h-12, `icon` h-11 w-11. Props: `loading` (opacity-70 + pointer-events-none), `asChild` (Slot pattern). rounded-md, ring-2 focus ring. |
| Input | `ui/input.tsx` | h-11, rounded-md, border-input, ring on focus, disabled 50% opacity. |
| Label | `ui/label.tsx` | Form label, paired with htmlFor. |
| Select | `ui/select.tsx` | Native `<select>` h-11 w-full rounded-md border-input; exports `SelectOption`, plus `Trigger/Value/Content/Option` aliases for API compatibility. |
| Textarea | `ui/textarea.tsx` | Multi-line input, same token language. |
| Card | `ui/card.tsx` | `Card` (rounded-lg border-input bg-card shadow-sm) + `CardHeader` (p-6, flex-col space-y-1.5), `CardTitle` (text-2xl semibold tracking-tight; pages typically override to `text-lg`), `CardContent` (p-6 pt-0), `CardFooter`. |
| Badge | `ui/badge.tsx` | Variants: `default` (muted), `secondary`, `destructive`, `caution`, `healthy`, `info`. rounded-full, xs semibold. |
| StatusBadge | `fields/status-badge.tsx` | Dot + label pill, palette from `STATUS_TONE`/`STATUS_DOT`; never colour alone (dot + text). |
| FreshnessBadge | `fields/status-badge.tsx` | Fresh/Delayed/Stale/Missing pill via `FRESHNESS_TONE`. |
| Progress | `ui/progress.tsx` | Determinate bar (moisture / completion). |
| Switch | `ui/switch.tsx` | Binary toggle. |
| Checkbox | `ui/checkbox.tsx` | Terms/consent. |
| Separator | `ui/separator.tsx` | Horizontal 1px divider (border). |
| Dialog | `ui/dialog.tsx` | `fixed inset-0 z-50`, backdrop `bg-black/40 backdrop-blur-sm`, centred `max-w-md` panel: rounded-lg border-input bg-background shadow-lg p-6. Sub-parts: DialogContent/Header/Title/Description/Close. |
| Toast | `ui/toast.tsx` | `default | destructive | healthy | info`; `ToastTitle`, `ToastDescription`. |
| EmptyState | `ui/empty-state.tsx` | Dashed border rounded-lg, icon (muted), title, description (max-w-md), optional action. |
| Skeleton | `ui/skeleton.tsx` | Pulse placeholder, e.g. h-24/h-72 blocks. |

### Layout components (`frontend/components/layout/`)

| Component | Role |
|---|---|
| `AppSidebar` | Desktop (`lg+`) persistent nav. Logo + app name, collapse chevron. Nav items (icon + i18n label): Dashboard (LayoutDashboard), My Fields (Map), Sensor Readings (Activity), Guidance (Sprout), Weather (Sun), Reports (FileText). Separated below: Register Field (Plus). Pinned bottom: Settings (Settings), Help (CircleHelp), LanguageSelect, Logout (LogOut). Active item = `bg-secondary text-secondary-foreground`; hover = `hover:bg-accent/50`. Collapsed 76px = icons only + tooltips via `title`. |
| `MobileNavigation` | Fixed bottom bar (mobile/tablet only): Dashboard, Fields, Readings, Guidance + "More" (MoreHorizontal) button. Active = `text-primary` semibold. More sheet: slide-up rounded-t-xl panel with Register Field, Weather, Reports, Help, Settings, LanguageSelect, Logout; backdrop `bg-foreground/40`; `role="dialog"`. |
| `TopBar` | Sticky h-16 bar: left = mobile leaf logo (lg:hidden) + optional `pageTitle`/`breadcrumb` props; right = LanguageSelect (hidden xs), theme toggle (Sun/Moon ghost icon button, aria-pressed), profile pill link → `/settings` (initial-letter avatar in `bg-secondary` circle + full name, truncated max-w-[10rem]). |
| `PageContainer` | `<main id="main">`, `max-w-[1360px]`, `px-4 py-6 pb-24 sm:px-6 lg:px-8 lg:pb-10` (bottom padding clears mobile nav). Also exports `PageHeader` (title + description + right-aligned action). |
| `OfflineBanner` | Amber strip under top bar when `navigator.onLine === false` (role=status, WifiOff icon, `border-caution/40 bg-caution/15`). |
| `LanguageSelect` | Globe icon + native select, en/hi/kn/ta; `compact` hides label text. |
| `I18nProvider` / `LanguageProvider` / `useLanguage` | react-i18next wiring; resources `lib/translations/{en,hi,kn,ta}.ts`; fallback `en`. |
| `ProtectedLayout` | Client-side guard helper (middleware does primary enforcement). |
| `SessionProvider` | Supabase session context. |
| `i18n-provider.tsx` | i18n init + language state. |

### Feature components

- `components/fields/field-card.tsx` — Field summary card (name, crop · acres, StatusBadge, big tabular moisture %, target band, sensor ID, last-reading age; whole card is a link to `/fields/[id]`).
- `components/fields/field-intelligence-panel.tsx` — ML prediction + schedule accept/complete/skip panel on field detail.
- `components/fields/status-badge.tsx` — see above.
- `components/guidance/guidance-panel.tsx` — Irrigation guidance rendering (headline, explanation, reason).
- `components/weather/weather-current.tsx` — `WeatherCurrentCard`: conditions, temp, humidity, wind, source, retrieval time, retry on failure.
- `components/analytics/irrigation-schedule-list.tsx` — Accept/skip/complete schedule entries with volumes/durations, confidence, priority badges.
- `components/analytics/moisture-trend-panel.tsx` — Moisture history chart + field selector + thresholds.
- `components/analytics/water-charts.tsx` — `WaterConsumptionChart`, `WaterTrendChart`, `FieldWaterUsageChart`, `CropWaterUsageChart`, `PlannedVsActualChart`, `formatLitres`.
- `components/analytics/weather-impact-panel.tsx` — Current + 5-day impact summary on dashboard.
- `components/dashboard/moisture-chart.tsx` — `ResponsiveLineChart` Recharts line with threshold bands.
- `components/dashboard/time-filter.tsx` — Range filter (24h / 7d / 30d).

---

## 4. Global chrome & app shell behaviour

- **Root layout** (`app/layout.tsx`): `<html lang="en" suppressHydrationWarning>`, Inter via next/font, `themeInitScript` (no-flash dark mode), `I18nProvider > SessionProvider`, service worker registered in production only (unregistered in dev), metadata: title "Verdant", description, manifest `/manifest.json`, icons (192/512/180/32), OpenGraph siteName, themeColor light `#183D32` / dark `#151D19`, viewport width=device-width initialScale=1.
- **`/`** redirects client-side to `/auth/login`.
- **`(app)` group layout**: skip-to-content link, `AppSidebar`, column of `TopBar` → `OfflineBanner` → `PageContainer{children}`, `MobileNavigation`.
- **`auth` group layout**: bare `min-h-screen` wrapper (no shell).
- **Middleware** (`middleware.ts`): Supabase JWT cookie session; unauthenticated → `/auth/login?redirectTo=<path>`; authenticated visiting `/auth/*` → `/dashboard`; `/offline`, `/manifest.json` public.
- **PWA**: `public/manifest.json` (name "Verdant - Smart Irrigation", short_name Verdant, start_url `/dashboard`, display standalone, background `#F6F5EF`, theme `#183D32`, portrait, lang en, categories agriculture/weather/utilities), `sw.js` service worker, offline fallback page at `/offline`.

---

## 5. Complete page inventory (18 routes)

Route groups: `(auth)` public, `(app)` protected. All app screens are behind Supabase auth (middleware).

| # | Route | Group | Title / purpose | Key sections |
|---|---|---|---|---|
| 1 | `/` | root | Redirect → `/auth/login` | — |
| 2 | `/offline` | root | PWA offline fallback | Centred "You are offline" + retry link to `/dashboard` |
| 3 | `/auth/login` | auth | Sign in with Supabase (email/password + Google OAuth) | Split hero (logo + tagline) + card: email, password (show/hide), "Sign in", Google button, "or" divider, register + forgot-password links |
| 4 | `/auth/register` | auth | Create account | Centred card: logo, register title, full name, email, password + confirm (show/hide, min 6), preferred language Select (EN/हिन्दी/ಕನ್ನಡ), terms Checkbox, "Register", login link |
| 5 | `/auth/forgot-password` | auth | Request reset email | Mail icon, email input, "Send reset link", success/error banners, register/login links |
| 6 | `/auth/reset-password` | auth | Set new password (via `?code=`) | Lock icon, new password (min 6), submit → redirect to `/auth/login?next=…`; invalid-link state if no code |
| 7 | `/auth/callback` | auth | Route handler (not a page) | Exchanges OAuth/email code for session → `next` (default `/dashboard`) or back to login with error |
| 8 | `/dashboard` | app | Farmer home / overview | Greeting header (name + date) with Add Reading / Add Field buttons; **1 Overview** 6-up KPI cards (Total fields, Healthy, Needing attention, Water used today, Scheduled volume today, Sensors reporting) + data notes; **2 Soil moisture trends** (MoistureTrendPanel, 2fr) + **5 Weather impact** card (1fr); **4 Irrigation schedule** card with decision-support info notice + IrrigationScheduleList (pending/accepted only); **3 Water consumption analytics** 2×2 grid (Daily, Weekly trend, Field-wise, Planned vs actual); **6 Crop & field insights** 3-up (Moisture status distribution with StatusBadge + %, Crop-wise usage chart, Fields needing updated measurements); **Model transparency** card (status badge validated/caution, active predictor, training samples / required, span days); **Fields** grid (FieldCards, view all); **Priority / attention list** (status, reason sentence, links); **Recent activity** timeline (irrigation events); footnote with TrendUp icon |
| 9 | `/fields` | app | My Fields — list + filter | Header + Register Field button; search input (name/crop) + status filter Select + "showing N of M"; responsive FieldCard grid (`sm:2 xl:3`) with attention-first sort; empty states (no fields / no matches with Clear filters) |
| 10 | `/fields/new` | app | Register Field (multi-section form) | Back link; sections (icon+heading cards): **Identification** (field name*, farmer name* (prefilled from profile), location*, village/district/state, latitude/longitude), **Agriculture** (crop Select: Rice/Wheat/Maize/Cotton/Sugarcane/Tomato/Ragi/Other; soil Select: Red/Black/Loamy/Sandy/Clay/Other; growth stage Select: Seedling/Vegetative/Flowering/Fruiting/Maturity/Harvest; area acres*; sowing date), **Sensor** (optional: sensor identifier, sensor type Select, installation date); validation, error banner, success screen (CheckCircle2, sensor warning vs added, actions: open field / add first reading / add another) |
| 11 | `/fields/[id]` | app | Field detail | Back link; header (name + StatusBadge, crop · acres · village, Edit / Delete buttons); created=1 success banner; 3 KPI cards (Current moisture % + FreshnessBadge + age, Latest soil temperature, Guidance target band low–high); **Irrigation guidance** card (GuidancePanel); **Field intelligence** section (FieldIntelligencePanel: prediction + schedule actions); grid: moisture chart card (ResponsiveLineChart, 24h/7d/30d filter) + right column (Sensor health card: sensors list, freshness, last reading, source, validation status, ingested-at, no-readings warning; Weather card with WeatherCurrentCard + link to /weather?field=); **Add sensor** card (identifier/type/date + submit); **History table** (timestamp, moisture, temp, source, growth stage); **Field details** grid (location, village/district, sowing, stage, soil, area); delete confirmation Dialog (alertdialog) |
| 12 | `/fields/[id]/edit` | app | Edit field | Back link; Identification card (name, farmer, village/district/state, area, lat/long with min/max), Agriculture card (crop/soil/stage/sowing); Save / Cancel |
| 13 | `/readings` | app | Sensor readings — record + history | Header + Export CSV button (→ /reports); grid `lg:3`: **Record a reading** card (field Select, sensor Select auto-populated per field, growth stage Select (defaults from field), moisture %* input, soil temperature °C, date + time split inputs, manual-entry notice, submit) + **Readings history** card (table: timestamp, field, sensor, moisture %, temp, source; shows latest 100) |
| 14 | `/guidance` | app | Irrigation guidance + today's schedule | Header (title + date · timezone); info card: decision-support notice + 3 stats (Needs irrigation / Can wait / Uncertain counts) + total estimated litres today; sections: **Needs irrigation** (priority critical/high/medium) as IrrigationScheduleList with date; **Uncertain**; **Can wait** (low); **Field guidance** grid of per-field cards (sprout icon, link, status Badge, headline, explanation, reason); link to all fields |
| 15 | `/weather` | app | Weather — current + 5-day | Header; field Select card (auto-select if ?field= or single field); grid 2-col: **Current conditions** card (WeatherCurrentCard, onRetry) + **5-day forecast** card (per day: date, conditions, temp°C, rain probability %, wind km/h, humidity %); footnote; demo-data disclaimer when no OpenWeatherMap key |
| 16 | `/reports` | app | Water usage reports (measured data only) | Header; **Core metrics** 4-up (Today / This week / This month litres + event counts, Average per event +/week) + secondary strip (litres/acre, avg interval days, unmeasured events) + data notes; **Consumption** card with day/week/month granularity toggle + WaterConsumptionChart (h=280); **Comparisons**: field-wise usage, crop-wise usage, planned vs actual, weekly trend, period comparison card (previous/current litres, change with +/-); **Measured events** table (date, litres, events); **Estimate vs actual per schedule** table (field, date, planned, actual, diff %) — only if data exists; unit note footnote |
| 17 | `/settings` | app | Account settings | Max-w-2xl; **Profile** card (full name, email read-only disabled with "emailReadOnly" hint, preferred language Select (EN/हिन्दी/ಕನ್ನಡ/தமிழ்), theme Select (System/Light/Dark), Save with success banner); **Account** card (Change password link w/ ShieldCheck + chevron, Onboarding link → /onboarding (see §7), divider, Logout outline button in destructive text → confirmation Dialog); footnote "only saved preferences" |
| 18 | `/settings/password` | app | Change password | (Rendered outside app shell — `min-h-screen flex items-center justify-center`, max-w-md) Lock icon, current / new (min 6) / confirm password, submit, success banner, back to settings link |

### Pages referenced but NOT implemented (broken links)

- `/help` — linked from sidebar bottom items, mobile "More" sheet. No `app/help/page.tsx` → 404.
- `/onboarding` — linked from Settings → Account. `app/onboarding/` directory exists but is empty → 404.

---

## 6. Per-page layout & design notes (exact composition)

### Auth pages (login / register / forgot / reset)

Shared pattern: `min-h-screen flex items-center justify-center bg-background px-4`; content `w-full max-w-md` (login: `max-w-2xl` with two-column `lg:flex-row` split — left pane = primary-icon leaf logo + app name + tagline, right pane = card; stacks on mobile). Card header centred (title + subtitle). Error banner: `rounded-md/lg border-destructive bg-destructive/5 text-destructive text-sm p-3/4`. Success banner: healthy variant. Primary submit button `w-full`. Inputs 44px with 2px focus ring. Password fields have absolute-positioned eye toggle (`aria-label="Toggle password visibility"`). Links `text-primary font-medium hover:underline`.

### App pages — shared anatomy

```
header (flex justify-between, stack → row on sm)
  └ h1 text-2xl bold tracking-tight + p.text-sm muted subtitle
  └ optional right-side action(s) (Button sm/outline or plain link)
error banner (role=alert, destructive) / success banner (role=status, healthy)
content sections (space-y-6)
  └ h2 text-lg font-semibold with aria-labelledby
  └ Cards / grids (gap-4, sm:grid-cols-2, lg:grid-cols-3 / xl:grid-cols-3)
```

- Grid rhythm: `grid gap-4`; page wrapper `space-y-6`; section internals `space-y-3`.
- KPI metric cards (dashboard/reports): `CardContent flex items-center gap-3 p-4`, icon in tinted square (`rounded-md p-2` with tone like `bg-info/10 text-info`), label `text-xs muted`, value `text-xl font-bold tabular-nums`.
- Skeleton loading states replace content (dashboard: h-9 + 4×h-24 + 2×h-72; fields: 4×h-36; reports: 4×h-24 + h-72).
- All data failures isolated to the affected widget (`.catch(() => null)` per request) with retry buttons calling `loadData`.
- Empty states everywhere instead of fake data (no fields, no readings, no measured water, no forecast, no guidance).
- Tables: `overflow-x-auto`, `text-left text-sm`, `thead border-b border-input text-muted-foreground`, rows `border-b border-input/50`, `tabular-nums` numerics, whitespace-nowrap timestamps.
- Charts: ResponsiveContainer/Recharts; moisture line with low/high threshold bands; water charts (bar/line/area) using token colours (`info`, `secondary`, `primary`); legends/tooltips use surface tokens.

### Dashboard layout (most complex page) — vertical order

1. Greeting header + actions → 2. No-fields EmptyState **or** content: Overview KPI (6) → Schedule card → Moisture trends + Weather impact row → Water analytics 2×2 → Insights 3-up → Model transparency card (only if ML status loaded) → Fields grid → Priority list (only if attention fields exist) → Recent activity → footnote. All sections carry `aria-labelledby`.

### Settings page

`max-w-2xl` single column; email field `readOnly disabled className="bg-muted/50"`; theme/language selects apply immediately on save (`setLanguage`, `applyTheme` toggling `.dark` + `localStorage.theme`). Logout confirmed via alertdialog.

---

## 7. Status, moisture & freshness semantics (used across badges)

Moisture status thresholds (default, crop-aware, configurable server-side):

| Status | Band | Tone |
|---|---|---|
| Low / below band | < ~30% (or below crop threshold) | Caution (`--caution`) |
| Moderate | 30–44% | Caution/secondary |
| Healthy | 45–75% | Healthy (`--healthy`) |
| High / above band | > ~75% | Info |
| Sensor unavailable / no data | — | Muted/caution |
| Sensor no readings | — | Caution |

Freshness: **Fresh** ≤15 min · **Delayed** 15–60 min · **Stale** >1 h · **Missing** none. Shown as `FreshnessBadge` + human age label (`ageLabel`: minutes/hours/days ago, localised EN/HI/KN).

Schedule priority badges: `critical` → destructive, `high`/`medium` → caution, `low` → healthy/secondary, `uncertain` → info. Entry statuses: pending / accepted / completed / skipped. Model status badge: `validated` → healthy, otherwise caution.

Alerts (backend): type (low/high moisture, stale sensor, missing reading, expected rainfall) + severity + field + trigger value + timestamp; rendered as attention list items, not toast popups.

---

## 8. Internationalisation

- i18next + react-i18next; resources: `en`, `hi`, `kn`, `ta` (~770 keys each). Fallback `en`. EscapeValue false (React escapes).
- Selectable in UI: EN / हिन्दी / ಕನ್ನಡ / தமிழ் (Settings + top bar + sidebar/more sheet compact selectors). Tamil is fully present in `ta.ts` and the settings dropdown.
- All strings via `t()`; dates/numbers via `Intl` with `i18n.language` (`formatDate`, `formatDateTime`, `formatNumber`, `formatLitres`).
- Layouts sized for long Indic strings; `truncate` + wrapping where needed; 44px targets preserved.

---

## 9. Accessibility

- Skip-to-content link (app shell); `<main id="main">`.
- Colour never sole indicator: status badges carry dot + text; freshness badges carry text.
- `role="alert"`/`role="status"` on error/success banners; `aria-live`-equivalent semantics via those roles.
- Keyboard: visible 2px ring `--ring` + 2px offset on every interactive element; `focus-visible` only; dialogs trap intent via `role="dialog/alertdialog" aria-modal="true"` labelled by title id; mobile "More" button `aria-expanded/aria-controls`; chart range toggles `aria-pressed`; icon-only buttons carry `aria-label`.
- Screen readers: `sr-only` labels (search field, close buttons, table context, language label); decorative icons `aria-hidden`.
- Safe areas: mobile nav `pb-[env(safe-area-inset-bottom)]`; more sheet `pb-[calc(1rem+env(safe-area-inset-bottom))]`.
- Contrast: WCAG AA target via token pairs; functional colours re-tuned for dark mode.

---

## 10. Responsive behaviour matrix

| Element | Mobile | Tablet (≥640) | Desktop (≥1024) |
|---|---|---|---|
| Sidebar | hidden | hidden | fixed 248px (toggle → 76px) |
| Top bar | logo + theme + avatar | + language select | + optional pageTitle/breadcrumb |
| Bottom nav | 4 primary + More | same | hidden |
| Page padding | px-4 py-6 pb-24 | px-6, pb-24 | px-8 pb-10 |
| Field/KPI grids | 1 col | 2 col | 3–6 col (dashboard 6-up at xl) |
| Field detail chart row | stacked | stacked | `lg:grid-cols-3` (chart spans 2) |
| Readings page | stacked | stacked | `lg:grid-cols-3` (history spans 2) |
| Reports granularity toggle | wrap | inline | inline |
| Tables | horizontal scroll | horizontal scroll | full width |
| Settings | full width | max-w-2xl centred | same |

---

## 11. Known UI gaps / inconsistencies

1. `/help` linked from sidebar + mobile More sheet — **no page exists** (404).
2. `/onboarding` linked from Settings → Account; `app/onboarding/` is an empty directory — **404**.
3. Settings language dropdown offers Tamil (`ta`) while register page offers only en/hi/kn; design doc says Tamil "prepared, not selectable" — implementation selects it.
4. Design doc specifies Manrope (en) + Noto Devanagari/Kannada via next/font; code loads **Inter only** and relies on system fonts for Indic scripts.
5. FieldCard "isAttention" sort uses status weighting but `/fields` filter dropdown uses raw status values; minor cosmetic inconsistency vs `STATUS_ORDER`.
6. `Settings → /onboarding` and `help` keys exist in translations (`help.*`, `onboarding.title`) but screens are unimplemented.

---

## 12. File map (UI surface)

```
frontend/
├── app/
│   ├── layout.tsx                 # root: fonts, theme script, providers, PWA/SW
│   ├── page.tsx                   # / → redirect /auth/login
│   ├── globals.css                # all CSS variables (light/dark), base layer
│   ├── offline/page.tsx           # PWA fallback
│   ├── auth/
│   │   ├── layout.tsx             # bare wrapper
│   │   ├── login/page.tsx
│   │   ├── register/page.tsx
│   │   ├── forgot-password/page.tsx
│   │   ├── reset-password/page.tsx
│   │   └── callback/route.ts      # OAuth/email code exchange
│   └── (app)/
│       ├── layout.tsx             # sidebar + topbar + offline banner + mobile nav
│       ├── dashboard/page.tsx
│       ├── fields/page.tsx
│       ├── fields/new/page.tsx
│       ├── fields/[id]/page.tsx
│       ├── fields/[id]/edit/page.tsx
│       ├── readings/page.tsx
│       ├── guidance/page.tsx
│       ├── weather/page.tsx
│       ├── reports/page.tsx
│       └── settings/page.tsx
│       └── settings/password/page.tsx
├── components/
│   ├── ui/                        # button input label select textarea card badge
│   │                              # progress switch checkbox separator dialog toast
│   │                              # empty-state skeleton
│   ├── layout/                    # sidebar top-bar mobile-navigation page-container
│   │                              # offline-banner language-select i18n-provider …
│   ├── fields/                    # field-card status-badge field-intelligence-panel
│   ├── guidance/                  # guidance-panel
│   ├── analytics/                 # irrigation-schedule-list moisture-trend-panel
│   │                              # water-charts weather-impact-panel
│   ├── dashboard/                 # moisture-chart time-filter
│   └── weather/                   # weather-current
├── lib/
│   ├── i18n.ts, translations/{en,hi,kn,ta}.ts
│   ├── api.ts, types.ts, utils.ts, status.ts
│   └── supabase/client.ts (+ server)
├── middleware.ts                  # auth redirects
├── tailwind.config.ts             # tokens → utilities
└── public/manifest.json, sw.js, icons/
```
