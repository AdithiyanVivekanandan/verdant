# Verdant — Architecture Migration Inventory (Phase 0 Audit)

Generated: 2026-12-03
Source stacks being retired: SvelteKit (`infosys/web`) + Go Fiber (`infosys/api`)
Target required stack: **Next.js + TypeScript (`infosys/frontend`)** + **Python FastAPI (`infosys/backend`)** + **PostgreSQL / TimescaleDB + Alembic** + **MLflow**

---

## 1. Backend API Endpoint Inventory (Go Fiber -> FastAPI)

| Capability | Current Go Endpoint (`infosys/api`) | Target FastAPI (`infosys/backend`) | Status | Verification |
|---|---|---|---|---|
| Health & Observability | `GET /health`, `GET /metrics` | `GET /health`, `GET /api/v1/health/detailed`, `GET /metrics` | Migrating | `test_health_and_metrics` |
| Auth & Profile | `GET/PATCH /api/v1/auth/me`, `POST /profile`, `POST /login`, `POST /register`, `POST /logout` | `app/api/v1/endpoints/auth.py` (Supabase JWKS RS256/ES256 + HS256 + ownership) | Partial -> Full | `test_auth_and_ownership` |
| Fields & Sensors | `/api/v1/fields/*`, `/:field_id/sensors`, `/:field_id/sensors/health` | `app/api/v1/endpoints/fields.py` | Partial -> Full | `test_fields_crud_and_health` |
| Sensor Ingestion (REST + MQTT + CSV + Calibration) | `POST /sensors/ingest`, `POST /sensors/mqtt`, `POST /sensors/import-csv`, `GET /sensors/raw`, `PATCH /sensors/:id/calibration`, `GET /sensors/latest/:field_id` | `app/api/v1/endpoints/sensors.py` + `app/services/sensor_ingestion.py` (validation, dedup, out-of-order, quality flags) | Partial -> Full | `test_sensor_ingestion` |
| Weather & Snapshots | `GET /weather/providers`, `/current/:field_id`, `/forecast/:field_id`, `/snapshots/:field_id` | `app/api/v1/endpoints/weather.py` + `app/services/weather.py` (OpenWeatherMap + Tomorrow.io + caching + freshness) | Partial -> Full | `test_weather_service` |
| Dashboard | `GET /dashboard/summary`, `/fields`, `/alerts` | `app/api/v1/endpoints/dashboard.py` | Exists -> Enhance | `test_dashboard` |
| Guidance & FAO-56 | `GET /guidance/`, `GET /guidance/:field_id` | `app/api/v1/endpoints/guidance.py` + `app/services/agronomy.py` | Exists -> Enhance | `test_agronomy` |
| Irrigation & Predictions | `/irrigation/predictions/:field_id`, `/history`, `/ml/schedule/:field_id`, `/schedule/today`, `/schedule/:id/accept|skip|complete`, `/events`, `/settings`, `/preferences` | `app/api/v1/endpoints/irrigation.py` + `app/services/irrigation.py` | Exists -> Enhance | `test_api_irrigation` |
| Analytics | `/analytics/dashboard`, `/water-usage`, `/water-usage/trends` | `app/api/v1/endpoints/analytics.py` | Exists | `test_scheduling_and_analytics` |
| ML Training, Serving & Benchmarks | `GET /ml/models/status`, `GET /ml/benchmark`, `POST /ml/models/train`, `POST /ml/predict` | `app/api/v1/endpoints/ml.py` (RF, HistGB/GBDT, LSTM/MLP, baselines, multi-horizon 1h/6h/12h/24h, MLflow) | Partial -> Full | `test_ml_pipeline` |
| Farm-Wide Intelligence & Decision | `GET /decision/farm`, `/decision/field/:id`, `/decision/field/:id/history` | `app/api/v1/endpoints/decision.py` + `app/services/farm_intelligence.py` | New in FastAPI | `test_farm_intelligence` |
| Daily Brief & Timeline | `GET /brief/today`, `/brief/timeline`, `GET/PUT /brief/preferences` | `app/api/v1/endpoints/brief.py` + `app/services/brief.py` (EN/HI/KN, evidence-grounded, change detection, resolved alerts) | New in FastAPI | `test_daily_brief` |
| AI Copilot & Conversations & Memory | `POST /copilot/chat`, `/ai/chat`, `/sarvam-chat`, `/copilot/diagnostics`, `/conversations/*`, `/memory/*` | `app/api/v1/endpoints/copilot.py`, `conversations.py` + `app/services/ai_copilot.py` (Sarvam AI + Ollama + deterministic fallback) | New in FastAPI | `test_copilot_and_conversations` |
| Knowledge RAG | `POST /knowledge/search`, `GET /knowledge/sources` | `app/api/v1/endpoints/knowledge.py` | New in FastAPI | `test_knowledge` |
| Farm Tasks & Agent Approvals | `/tasks/*`, `/agent/confirmations`, `/confirm`, `/reject`, `/audit` | `app/api/v1/endpoints/tasks_agent.py` | New in FastAPI | `test_tasks_and_agent` |
| Soil Lab, Crop Cycles, Fertilizer & Crop Rec | `/fields/:id/soil-analyses`, `/crop-cycles`, `/agronomy/fertilizer-plan`, `/agronomy/crop-recommend` | `app/api/v1/endpoints/agronomy_planner.py` | New in FastAPI | `test_agronomy_planner` |
| Realtime Events (SSE / WS) | Polling + Voice WS | `GET /api/v1/realtime/stream` (SSE with event IDs & idempotency) + `WS /api/v1/voice/ws` | New in FastAPI | `test_realtime_sse` |
| Continuous Ops & Vision | `/ops/*`, `/vision/*` | `app/api/v1/endpoints/ops.py`, `app/api/v1/endpoints/vision.py` | New in FastAPI | `test_ops_and_vision` |

---

## 2. Database Schema & Migrations Inventory

Existing Alembic migrations in `infosys/backend/alembic/versions/`:
- `0001_initial_schema.py`: `profiles`, `fields`, `sensors`, `sensor_readings`, `weather_records`, `alerts`
- `0002_schema_transition.py`: schema alignment
- `0003_supabase_auth.py`: Supabase UUID auth alignment
- `0004_irrigation_intelligence.py`: `irrigation_events`, `irrigation_schedules`, `irrigation_predictions`, `field_irrigation_settings`, `farmer_irrigation_preferences`

Missing tables from Go migrations (`001`–`009`) to add in `0005_complete_platform_schema.py`:
- `farmer_brief_preferences`, `farm_timeline_events` (`001_farm_brief.sql`)
- `knowledge_sources`, `knowledge_records` (`002_knowledge_base.sql`)
- `conversations`, `messages`, `farmer_memory`, `profiles` extra columns (`003_conversations_memory.sql`)
- `farm_tasks`, `tool_confirmations`, `ai_audit_logs` (`004_phase3_tasks_confirmations_audit.sql`)
- `soil_analyses`, `crop_cycles` (`005_phase4_agronomy_soil_crops.sql`)
- `vision_diagnoses` (`006_phase5_vision_diagnoses.sql`)
- `sensor_readings_raw`, `weather_forecast_snapshots`, `sensors` calibration/health columns (`007_milestone1_sensors_weather_snapshots.sql`)
- `farmer_feedback_outcomes`, `model_ops_audits`, `profiles.telemetry_feedback_consent` (`008_phase7_continuous_ops.sql`)
- `decision_snapshots` (`009_decision_history.sql`)

---

## 3. Frontend Inventory (SvelteKit -> Next.js)

| Screen / Feature | SvelteKit (`infosys/web`) | Next.js (`infosys/frontend`) | Target Action |
|---|---|---|---|
| Home / Daily Brief | `+page.svelte` + `FarmBrief.svelte` | `app/(app)/dashboard/page.tsx` + `components/dashboard/now-brief.tsx` | Upgrade to Farm-Wide Daily Brief primary home screen |
| Fields & Field Details | `fields/+page.svelte`, `fields/[id]/+page.svelte`, `fields/new` | `app/(app)/fields/*` | Ensure parity: sensor health, calibration, soil lab, crop cycles, 1h/6h/12h/24h forecast |
| Record Measurement | `readings/+page.svelte` | `app/(app)/readings/page.tsx` | Add offline queue + sync state + calibration awareness |
| Watering Guide & Schedule | `guidance/+page.svelte`, `IrrigationIntelligenceCard.svelte` | `app/(app)/guidance/page.tsx` | Add ML multi-horizon + FAO-56 optimizer explanation |
| Weather | `weather/+page.svelte` | `app/(app)/weather/page.tsx` | Add forecast freshness, uncertainty, provider health, decision impact |
| Ask Verdant (AI Copilot) | `chat/+page.svelte` + `SarvamAssistant.svelte` | `app/(app)/chat/page.tsx` + `components/chatbot/sarvam-chatbot.tsx` | Add dedicated `/chat` route (4th primary nav tab), voice, EN/HI/KN, action confirmations |
| Reports & Analytics | `reports/+page.svelte` | `app/(app)/reports/page.tsx` | Verify lazy-loaded lightweight SVG/Recharts |
| Settings & Diagnostics | `settings/+page.svelte`, `settings/diagnostics` | `app/(app)/settings/*` | Add brief preferences, offline queue manager, diagnostics |
| PWA & Offline | `service-worker.js`, `manifest.webmanifest` | `public/sw.js`, `public/manifest.json`, `lib/offline-queue.ts` | IndexedDB offline queue, background sync, cache invalidation on logout, low-end optimization |
