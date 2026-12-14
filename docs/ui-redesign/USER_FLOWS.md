# Verdant — Core User Flows

**Date:** 2026-12-07

---

## Flow 1: Morning Farm Check & Irrigation Decision (Farmer)
1. Farmer opens `/` on phone (or PWA).
2. Sees **SmartDailyBrief** (top priority field + optional TTS Listen) and **4 Summary KPIs** (`Fields`, `Need Water`, `Moisture Avg`, `Active Alerts`).
3. Reviews **Today's Irrigation Schedule** and taps `Accept` or `Skip` with instant toast confirmation.
4. Checks **Priority Actions** (consistently aligned cards) and taps `Open Field` on a dry/stale plot -> navigates to `/fields/[id]`.
5. Inspects **120h Rain & Moisture** chart and **Pipe & Motor Hydraulics** estimate, then logs irrigation or dispatches motor command.

## Flow 2: Leaf Disease Check & Next-Crop Planning
1. Farmer opens `/fields/[id]` or `/chat`.
2. In `/fields/[id]`, uploads a leaf photo (or enters symptom text) in **Plant Disease ML Detection** -> views predicted disease, confidence, and treatment guidance.
3. Reviews **Next-Best-Crop** card (based on soil pH, moisture, and history) and **Soil pH** update form.
4. Or in `/chat`, attaches a leaf photo directly in a persistent conversation thread and asks follow-up questions in EN/HI/KN.

## Flow 3: Alert Threshold Setup & Multi-Channel Delivery (M3)
1. Farmer opens `/fields/[id]` -> **Alert Thresholds** (`FieldAlertConfigCard`) -> sets dry/excess/stale thresholds and saves -> optionally clicks `Evaluate Now`.
2. Farmer opens `/settings` -> enables **Browser Web Push** (via `sw.js` + VAPID), enters SMS phone / Email, sets **Quiet Hours**, and saves channel preferences.
3. When an alert triggers, farmer receives notification -> opens `/alerts` -> filters by severity/status -> views alert details and delivery jobs -> clicks `Acknowledge` or `Resolve`.

## Flow 4: Supervisor Escalation Review
1. Supervisor signs in and opens `/supervisor`.
2. Views KPI summary (`Assigned Farmers`, `Critical Unresolved`, `Active Unresolved`, `Jobs Delivered`) and **Queue & Provider Health**.
3. Reviews **Authorized Farm Alert History** and manages email preferences via `/settings`.

## Flow 5: Offline & Error Recovery
1. If network drops, `sw.js` serves cached shell or `/offline` with `Retry Home`.
2. If an API endpoint fails on any page, `ErrorState` displays a clear non-technical message with a `Retry` button rather than silent blank panels.
