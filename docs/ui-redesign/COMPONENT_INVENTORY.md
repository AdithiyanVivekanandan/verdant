# Verdant — Component Inventory

**Date:** 2026-12-07

---

## 1. Design System Primitives (`components/ui/`)

| Component | File | Purpose |
| --- | --- | --- |
| `PageHeader` | `components/ui/PageHeader.tsx` | Consistent editorial `h1`, subtitle, optional breadcrumb/back link, and responsive action slot |
| `MetricCard` | `components/ui/MetricCard.tsx` | Standardized KPI card with label, tabular mono value, optional sublabel/trend, and icon |
| `StatusBadge` | `components/ui/StatusBadge.tsx` | Semantic pill (`healthy`, `warn`, `critical`, `info`, `neutral`) with consistent contrast |
| `Skeleton` | `components/ui/Skeleton.tsx` | `SkeletonBlock` & `CardSkeleton` for non-jarring loading states |
| `EmptyState` | `components/ui/EmptyState.tsx` | Guided empty state with icon, title, description, and optional primary CTA |
| `ErrorState` | `components/ui/ErrorState.tsx` | Accessible error banner/card with plain-language message and `Retry` button |
| `ConfirmDialog` | `components/ui/ConfirmDialog.tsx` | Accessible modal confirmation dialog (replaces `window.confirm` where needed) |
| `ToastProvider` | `components/ui/Toast.tsx` | Lightweight toast notification context (`toast.success`, `toast.error`, `toast.info`) |

## 2. Domain Components (`components/`)

| Component | Status | Notes |
| --- | --- | --- |
| `AppShell.tsx` | Refined | Desktop sidebar + 320px-safe mobile header + 5-tab bottom bar + `More` drawer + language switcher |
| `VerdantLogo.tsx` | Retained | Terraced leaf SVG + editorial wordmark |
| `SmartDailyBrief.tsx` | Refined | i18n-aware collapsed/expanded brief + TTS `Listen` |
| `MoistureRangeBar.tsx` | Retained | Target band + current moisture bar |
| `FieldCard.tsx` | New | Reusable field summary card used on `/fields` and `/` |
| `EChartBox.tsx` | Retained | Responsive Apache ECharts container |
| `RainMoistureChart.tsx` | Retained | 120h rainfall + moisture + temperature dual-axis ECharts graph |
| `FarmPieCharts.tsx` | Retained | Crop area & field health ECharts donut charts |
| `VoiceAssistant.tsx` | Retained | Full/semi-duplex voice assistant modal |
| `FieldAlertConfigCard.tsx` | Retained | Per-field M3 alert thresholds & manual evaluation |

## 3. Shared Libraries (`lib/`)

| File | Purpose |
| --- | --- |
| `lib/api.ts` | Authenticated `fetch` wrapper (`verdant_token`) |
| `lib/i18n.tsx` | React `I18nProvider` + `useI18n()` hook + EN/HI/KN dictionary |
| `lib/pushNotifications.ts` | Browser Web Push subscription lifecycle |
