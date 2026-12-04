# Verdant — Feature Parity Report (SvelteKit/Go -> Next.js/FastAPI)

Date: 2026-12-04

## Route & Screen Parity

| Feature / Screen | Legacy SvelteKit (`infosys/web`) | Target Next.js (`infosys/frontend`) | Status |
|---|---|---|---|
| Home / Farm-Wide Daily Brief | `+page.svelte` + `FarmBrief.svelte` | `app/(app)/dashboard/page.tsx` + `components/dashboard/farm-daily-brief.tsx` | Migrated & Upgraded |
| Fields List | `fields/+page.svelte` | `app/(app)/fields/page.tsx` | Migrated |
| Register Field | `fields/new/+page.svelte` | `app/(app)/fields/new/page.tsx` | Migrated |
| Field Details + ML Schedule | `fields/[id]/+page.svelte` + `IrrigationIntelligenceCard.svelte` | `app/(app)/fields/[id]/page.tsx` + `components/fields/irrigation-intelligence-card.tsx` | Migrated & Realtime SSE |
| Edit Field | `fields/[id]/edit/+page.svelte` | `app/(app)/fields/[id]/edit/page.tsx` | Migrated |
| Record Measurement + Offline Queue | `readings/+page.svelte` | `app/(app)/readings/page.tsx` + `lib/offline-queue.ts` | Migrated & Offline-Safe |
| Watering Guide | `guidance/+page.svelte` | `app/(app)/guidance/page.tsx` | Migrated |
| Weather | `weather/+page.svelte` | `app/(app)/weather/page.tsx` | Migrated |
| Ask Verdant (AI Copilot) | `chat/+page.svelte` + `SarvamAssistant.svelte` | `app/(app)/chat/page.tsx` + `components/chatbot/sarvam-chatbot.tsx` | Migrated (Lazy-loaded) |
| Reports & Analytics | `reports/+page.svelte` | `app/(app)/reports/page.tsx` | Migrated |
| Settings & Diagnostics | `settings/*` | `app/(app)/settings/*` | Migrated |
| Auth (Login, Register, Reset) | `auth/*` | `app/auth/*` + Supabase SSR middleware | Migrated |
| Offline Fallback & PWA | `service-worker.js` | `public/sw.js` + `app/offline/page.tsx` + `public/manifest.json` | Migrated & Hardened |

## Backend API Parity

All Go Fiber route groups (`/auth`, `/fields`, `/sensors`, `/weather`, `/guidance`, `/analytics`, `/dashboard`, `/ml`, `/copilot`, `/knowledge`, `/conversations`, `/memory`, `/decision`, `/brief`, `/irrigation`, `/tasks`, `/agent`, `/agronomy`, `/vision`, `/ops`, `/realtime/stream`) are implemented in `infosys/backend/app/api/v1/endpoints/` with Pydantic validation and Supabase JWT + ownership checks.
