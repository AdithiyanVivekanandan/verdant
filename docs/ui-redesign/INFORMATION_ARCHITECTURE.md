# Verdant — Information Architecture

**Date:** 2026-12-07

---

## 1. Navigation Model

Verdant serves two primary user personas — **Farmers** (mobile-first, field-side) and **Supervisors / Agronomists** (desktop/tablet monitoring) — within one unified, role-aware shell (`AppShell`).

### Desktop Sidebar (`lg+`, 244px fixed)
1. **Primary Workspace**
   - **Home** (`/`) — Farm Today overview, SmartDailyBrief, schedules, priority actions, 120h telemetry
   - **Fields** (`/fields`) — Plot cards, search/filter, quick links to detail & edit
   - **Readings** (`/readings`) — Probe entry & telemetry log
   - **Guidance** (`/guidance`) — Daily farm-wide irrigation advice
   - **Weather** (`/weather`) — Current conditions, 5-day forecast, 120h rain/temp history
2. **Intelligence & Operations**
   - **Alerts** (`/alerts`) — Active alerts, severity filter, acknowledge/resolve, delivery status (with live unread badge)
   - **Reports** (`/reports`) — Water usage analytics, trends, ML model readiness
   - **Ask Verdant** (`/chat`) — Persistent AI agronomist chat + leaf disease photo diagnosis
3. **Configuration & Governance**
   - **Supervisor** (`/supervisor`) — Multi-farmer escalation & delivery health (shown cleanly with role-gated handling)
   - **Settings** (`/settings`) — Profile, EN/HI/KN language, Web Push / SMS / Email / Quiet Hours, Diagnostics link
   - **Help** (`/help`) — Agronomic & sensor onboarding guide
4. **Pinned Action**: `+ Register Field` (`/fields/new`) + Voice Assistant trigger (`Speak`).

### Mobile Navigation (`< lg`)
- **Top Sticky Header**: Verdant brand mark, compact **Speak** button, **Language** quick badge/toggle, **Theme** toggle, and **Alerts** bell icon with unread count.
- **Bottom Tab Bar (5 primary tabs, `min-h-[56px]`)**:
  1. `Home` (`/`)
  2. `Fields` (`/fields`)
  3. `Weather` (`/weather`)
  4. `Ask` (`/chat`)
  5. `More` (opens bottom sheet drawer with `Alerts`, `Readings`, `Guidance`, `Reports`, `Supervisor`, `Settings`, `Help`, `Register Field`, `Sign out`).

---

## 2. Route Hierarchy

```text
/                       Home (Farm Today) [alias: /dashboard]
├── /fields             All Fields Directory
│   ├── /fields/new     Register Field
│   └── /fields/[id]    Field Command Center (Moisture, ML, Hydraulics, Soil pH, Next Crop, Vision, Alerts)
│       └── /fields/[id]/edit
├── /readings           Manual Moisture & Temp Entry
├── /guidance           Farm-Wide Irrigation Guidance
├── /weather            Field Weather, 5-Day Forecast & 120h History
├── /alerts             M3 Alert & Notification Centre
├── /reports            Water Usage & ML Model Reports
├── /chat               Ask Verdant (Memory + Leaf Disease Upload)
├── /supervisor         Supervisor Escalation & Delivery Ops
├── /settings           Profile, Language, Push/SMS/Email Channels
│   ├── /settings/diagnostics
│   └── /settings/password
├── /help               Agronomic & Sensor Guide
├── /login              Sign In [alias: /auth/login]
├── /auth/register      Create Account
├── /auth/forgot-password
├── /auth/reset-password
└── /offline            Offline Fallback
```
