# Verdant Design System

**Working name:** Verdant
**Product:** AI-Powered Smart Irrigation System for Predictive Water Management and Crop Optimization
**Primary user:** Farmers in India
**Status:** Shipped token reference. `DESIGN.md` is the canonical design specification; this file records those tokens as they exist in code. If the two disagree, `frontend/components/layout/mui-provider.tsx` and `DESIGN.md` win.

---

## 1. Visual identity

**Design direction:** Botanical / Earth / Instrument

The application should feel:
- Calm
- Professional
- Trustworthy
- Minimal
- Contemporary
- Agriculture-specific
- Easy to understand

**Avoid:**
- AI-generated generic SaaS appearance
- Excessive gradients
- Glassmorphism
- Random illustrations
- Oversized hero sections
- Excessive rounded cards
- Decorative charts
- Unnecessary animations
- Fake AI badges
- Repetitive content blocks
- Excessive dashboard metrics

---

## 2. Colour tokens

Values are the shipped MUI palette (`cssVariables: true`), read as `--mui-palette-*` custom properties. Hex values are the source; the names are the role.

### Light theme — warm paper and laurel

| Token | Hex | Usage |
|-------|-----|-------|
| `primary.main` | #386B55 | Primary buttons, active nav, links, brand |
| `primary.dark` | #294F40 | Pressed primary, selected nav label |
| `primary.light` | #E5EEE9 | Tinted primary surfaces, selected nav background |
| `primary.contrastText` | #FFFFFF | Text on primary |
| `secondary.main` | #647F9B | Secondary actions, supporting accents |
| `success.main` | #43866A | Healthy moisture, confirmed actions |
| `warning.main` | #A66F24 | Low moisture, attention needed |
| `error.main` | #C65B4E | Errors, destructive actions, critical alerts |
| `info.main` | #5485B4 | Informational notices, stale data |
| `background.default` | #F5F5F2 | Page background (warm paper) |
| `background.paper` | #FFFFFF | Cards, sheets, elevated surfaces |
| `text.primary` | #252B29 | Headings, body copy, labels |
| `text.secondary` | #707873 | Helper text, captions, metadata |
| `divider` | #E6E7E2 | Borders, rules, input outlines |
| `action.hover` | rgba(37, 43, 41, 0.045) | Row and control hover |
| `action.selected` | rgba(56, 107, 85, 0.10) | Selected rows and nav items |

### Dark theme (deliberately designed — not inverted)

| Token | Hex |
|-------|-----|
| `primary.main` | #8BBDA3 |
| `primary.dark` | #A8D2B9 |
| `primary.light` | #2D463B |
| `primary.contrastText` | #17271F |
| `secondary.main` | #A2BCD3 |
| `success.main` | #83B99B |
| `warning.main` | #E0B36F |
| `error.main` | #E58C80 |
| `info.main` | #8DB6DB |
| `background.default` | #171B19 |
| `background.paper` | #222825 |
| `text.primary` | #E7ECE9 |
| `text.secondary` | #AAB4AF |
| `divider` | #3A423D |

Functional colours are adjusted for readability in dark mode, not derived by inversion. Dark theme is checked on charts, tables, inputs, dropdowns, dialogs, sidebar, notifications, and moisture indicators.

**Known contrast gap:** `text.secondary` (#707873) measures 4.16:1 on `background.default` (#F5F5F2) and 4.54:1 on white — below WCAG AA (4.5:1) for the 14–15px copy it is used on. It is safe for decorative metadata; do not put anything a farmer must read in it until the token is darkened.

---

## 3. Typography

Two families, both self-hosted through `next/font/google` so they survive offline use:

| Role | Family | Where |
|------|--------|-------|
| Display | Source Serif 4 (`--font-display`) | `h1` page titles: `PageHeader`, auth screens |
| UI and body | Manrope (`--font-sans`) | Everything else, including section headings and card titles |
| Hindi | Noto Sans Devanagari | UI, headings, body |
| Kannada | Noto Sans Kannada | UI, headings, body |
| Tamil (prepared, not selectable) | Noto Sans Tamil | Future |

- Page titles: 1.5rem (24px), weight 700, line height 1.3, tracking −0.02em, balanced wrapping.
- Section headings: 1.125rem (18px), weight 600–650, sans.
- Card titles: 1.125rem (18px), weight 650, sans.
- Body: 0.9375rem (15px) / 1.5; secondary copy 0.875rem (14px) / 1.5.
- Serif is reserved for `h1`. Serif at 14–18px is harder to read on a phone in sunlight, so section and card headings stay sans.
- Use tabular numerals for measurements (moisture %, temperature °C). Headings use proportional numerals.
- Weights in use: 400, 600, 650, 700.

---

## 4. Design tokens

### Spacing (4px base)

| Step | Value | Usage |
|------|-------|-------|
| 1 | 4px | Tight internal padding |
| 2 | 8px | Component gaps, label to input |
| 3 | 12px | Section internal spacing |
| 4 | 16px | Default gap, card padding on mobile |
| 6 | 24px | Page section spacing, card padding |
| 8 | 32px | Page horizontal padding (desktop) |
| 12 | 48px | Major page breaks |

### Border radius

| Value | Usage |
|-------|-------|
| 6px | Small badges, inline callouts |
| 8px | Chips |
| 10px | Buttons, inputs |
| 14px | Cards (theme `shape.borderRadius`) |
| 18px | Sheets, dialogs |
| 9999px | Pills, avatars |

### Shadows

Flat at rest; depth appears only on interaction.

| Token | Value | Usage |
|-------|-------|-------|
| whisper | `0 1px 3px rgba(37,43,41,0.045)` | Cards at rest (light) |
| whisper-dark | `0 1px 3px rgba(0,0,0,0.18)` | Cards at rest (dark) |
| lift | `0 3px 14px rgba(37,43,41,0.12)` | Hovered field cards, menus |
| bottom-bar | `0 -3px 16px rgba(37,43,41,0.06)` | Fixed mobile navigation |

### Breakpoints

| Name | Min width | Behaviour |
|------|-----------|-----------|
| `xs` | 0 | Single column, bottom navigation, 16px page padding |
| `sm` | 600px | Two-column form rows |
| `md` | 768px | Sidebar appears, bottom navigation hidden |
| `lg` | 1280px | Sidebar stays expanded; below this it auto-collapses to 76px |
| `xl` | 1536px | Content capped at 1440px |

### Component sizing

| Element | Height | Notes |
|---------|--------|-------|
| Button | 44px min | Minimum touch target |
| Input | 46px min | `MuiOutlinedInput` |
| Icon button | 44px | Minimum touch target |
| Chip | 32px | 8px radius |
| Sidebar (desktop) | 100vh | 248px expanded, 76px collapsed |
| Top bar | 64px | Sticky |
| Bottom nav | 64px | Fixed; actions are 60px min |

### Focus states

- Ring: 3px at 38% of primary, 2px offset, plus a 1px paper gap so the ring reads on tinted surfaces
- Dark theme: 45% of primary for the same visibility
- Never remove the ring; never rely on colour shift alone

---

## 5. Component library (Verdant customised)

Each component follows the botanical design language. No generic shadcn/ui defaults.

### Application shell
- `AppSidebar` — Desktop persistent sidebar (248px / collapsed 76px)
- `MobileNavigation` — Fixed bottom navigation bar (4 destinations + More sheet)
- `TopBar` — Breadcrumbs, page title area, notification indicator, language, theme, profile
- `PageContainer` — Max-width constrained content area with 32px desktop padding
- `UserMenu` — Profile dropdown
- `ThemeSelector` — Light / Dark / System
- `LanguageSelector` — en / hi / kn

### Data presentation
- `MetricDisplay` — Label + large value + optional context + small icon
- `FieldCard` — Field summary: name, crop, area, location, moisture %, progress, status, sensor ID, last updated
- `MoistureIndicator` — Large percentage + progress bar + status label + colour
- `StatusLabel` — Text + colour + optional icon, accessible (colour not sole indicator)
- `SensorFreshnessIndicator` — Fresh / Delayed / Stale / Missing
- `WeatherSummary` — Current conditions + 5-day preview + source + retrieval time
- `AlertItem` — Severity, field, reason, timestamp, navigation
- `ActivityTimeline` — Field-specific events

### Data entry
- `FormSection` — Section heading + separator
- `FormField` — Label + input + validation message
- `FieldSelector` — Field dropdown with validation
- `SensorSelector` — Sensor dropdown, read-only when auto-populated
- `DateTimeInput` — Date + time, defaults to now
- `ValidationMessage` — Structured error text
- `SubmitButton` — Primary action with loading state

### Data tables
- `DataTable` — Responsive table with compact mobile rows
- `TableToolbar` — Search, filters, grid/list toggle
- `TablePagination` — Pagination controls
- `ExportAction` — CSV export

### Visualization
- `MoistureHistoryChart` — Line chart, Recharts, threshold bands, gaps for missing data
- `ForecastSummary` — Forecast row (preferred over decorative weather chart)

### Feedback
- `EmptyState` — Explanation + primary action
- `ErrorState` — Error message + retry
- `LoadingState` — Skeleton / spinner
- `ConfirmationDialog` — Destructive action confirmation
- `ToastNotification` — Success / error feedback

---

## 6. Moisture interpretation & alerts

Default demonstration thresholds (configurable, not hardcoded):
- < 30%: Low
- 30–44%: Moderate
- 45–75%: Healthy
- > 75%: High

Freshness states (operational defaults):
- Fresh: within 15 minutes
- Delayed: 15 minutes to 1 hour
- Stale: more than 1 hour
- Missing: no valid reading

Alert types: low moisture, high moisture, stale sensor, missing sensor reading, expected rainfall.

Each alert: type, severity, field ID, trigger value, trigger timestamp, explanation.

---

## 7. Data provenance

Every measurement has a traceable origin:
1. User-entered data
2. Actual IoT sensor data
3. External weather data
4. Backend-calculated data
5. Demonstration data

Sensor readings maintain: recorded timestamp, ingestion timestamp, sensor ID, field ID, data source, validation status, measurement values.

---

## 8. PWA

- Web app manifest
- Icons
- Service worker
- Installability
- Offline indicator
- Cached data labelled with last sync time
- No private data cached on shared devices

---

## 9. Accessibility

- Colour is never the only indicator
- Focus rings on all interactive elements
- Sufficient contrast (WCAG AA)
- Keyboard navigable
- Screen-reader labels
- Respect device safe areas (mobile)
- Large touch targets (44px minimum)
- Support long translations without clipping

---

## 10. File locations

- Design tokens (shipped): `frontend/components/layout/mui-provider.tsx` — MUI theme, palette, radii, component overrides
- Global CSS: `frontend/app/globals.css` — body stack, `h1` display face, focus ring, reduced motion
- Fonts: `frontend/app/layout.tsx` — `next/font/google` (Manrope, Source Serif 4), plus Noto fonts for Hindi and Kannada
- Components: `frontend/components/ui/*`, `frontend/components/layout/*`, `frontend/components/fields/*`
- Canonical design specification: `DESIGN.md`
- Design sidecar for tooling: `.impeccable/design.json`
- This file: token reference. It describes what shipped; it does not override `DESIGN.md`.
