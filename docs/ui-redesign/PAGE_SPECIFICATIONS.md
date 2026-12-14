# Verdant — Page Specifications

**Date:** 2026-12-07

---

## 1. Primary Pages

### Home (`/`)
- **Header**: `PageHeader` ("Farm Today", farm-wide status subtitle, `Refresh` + `+ Add Field`).
- **Top Strip**: `SmartDailyBrief` + 4 `MetricCard`s (`2x2` mobile, `4-col` desktop).
- **Main Grid**:
  - Left/Primary (`lg:col-span-7`): **Today's Irrigation Schedule** (accept/skip buttons with loading state), **All Fields Overview** (each row uses `MoistureRangeBar` + status badge + link), **120h Rain & Soil Moisture Chart** (with field selector).
  - Right/Secondary (`lg:col-span-5`): **Priority Actions** (uniform flex layout so `Open Field` never misaligns on mobile), **Farm Allocation & Health Pie Charts**.

### Fields Directory (`/fields`) & Field Detail (`/fields/[id]`)
- **`/fields`**: `PageHeader` + search/status filter pills (`All`, `Needs Water`, `Healthy`, `Stale`) + responsive 2-column `FieldCard` grid with `MoistureRangeBar`, crop/soil/area chips, and quick action.
- **`/fields/[id]`**: Clean sectioned layout:
  1. `PageHeader` with crop/soil/area/stage badges, `Edit`, `Log Reading`, and `Delete` (with confirmation dialog).
  2. **Irrigation Guidance & ML Optimizer** (`MoistureRangeBar`, FAO-56 recommendation, clean ML Optimizer callout without empty `()` glitch, 24h forecast).
  3. **120h Weather & Moisture History** (`RainMoistureChart`).
  4. **2-Column Analytical Cards on Desktop (`lg:grid-cols-2`)**:
     - Left: **Plant Disease ML Detection** (leaf photo upload + symptom text + diagnosis result) & **Next-Best-Crop & Soil pH**.
     - Right: **Pipe & Motor Hydraulics** (pipe diameter, distance from motor, drip/sprinkler spread, live flow/layer physics + motor command) & **Manual Irrigation Event Log**.
  5. **Alert Thresholds** (`FieldAlertConfigCard`).

### Weather (`/weather`)
- `PageHeader` + field selector.
- **Current Conditions Hero Card**: Temperature, weather icon, condition description, humidity, wind speed.
- **5-Day Forecast Strip**: Responsive cards (`grid-cols-1 sm:grid-cols-2 lg:grid-cols-5`) with condition icon, formatted date, temperature, and highlighted rain probability badge.
- **120h Weather & Moisture Chart**: `RainMoistureChart`.

### Ask Verdant (`/chat`)
- Responsive split layout: collapsible thread drawer on mobile, persistent 260px thread list on `md+`.
- Thread header with `+ New Chat`, active field context indicator, and message list with markdown rendering (`.assistant-markdown`).
- Composer bar with leaf image attachment preview, text input, and `Send` button (`min-h-[44px]`).

---

## 2. Secondary Pages

- **Alerts (`/alerts`)**: `PageHeader`, filter bar (Status + Severity), list/detail split on desktop (stacked on mobile), `Acknowledge` / `Resolve` actions, delivery job status badges (`delivered`, `pending`, `failed`).
- **Readings (`/readings`)**: Field selector, clean 2-step form (Moisture %, optional Soil Temp °C) with moisture preview bar, and formatted history table/cards.
- **Guidance (`/guidance`)**: `SmartDailyBrief` + structured per-field guidance cards with `MoistureRangeBar` and direct link to `/fields/[id]`.
- **Reports (`/reports`)**: Water usage summary KPIs, 7-day/30-day usage trend chart/table, ML model status badge, and `SmartDailyBrief`.
- **Settings (`/settings`)**: Tabbed or cleanly sectioned cards: Profile & Language (`en`/`hi`/`kn`), Browser Web Push (`subscribe`/`unsubscribe` + active devices), Notification Channels (SMS/Email/Push toggles + Quiet Hours), and links to `/settings/diagnostics` and `/settings/password`.
- **Diagnostics (`/settings/diagnostics`)**: Human-readable status cards for Backend & TimescaleDB, AI Copilot Providers, and ML Irrigation Model (no raw `JSON.stringify` wall).
- **Supervisor (`/supervisor`)**: 4 KPI cards, Queue & Provider Health grid, Authorized Farm Alert History list with severity badges.
- **Auth (`/login`, `/auth/register`, `/auth/forgot-password`, `/auth/reset-password`)**: Editorial split-screen login with EN/HI/KN language toggle, accessible form labels, and dev workspace quick-login.
- **Help (`/help`) & Offline (`/offline`)**: Structured agronomic onboarding cards and clean offline recovery card.
