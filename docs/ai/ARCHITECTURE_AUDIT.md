# Verdant AI — Architecture Audit & Baseline Report (Phase 0)

**Audit Date:** 2026-11-29  
**Workspace Audited:** `/home/r1phun73r/Documents/College-year-3/internship` (`infosys/api`, `infosys/web`, `infosys/backend`, `dataset/`, `runs/`, root scripts)  
**Production Code Modified During Audit:** None (strict Phase 0 read-only inspection and non-mutating baseline execution)

---

## 1. Executive Summary & Status Classification

Verdant already has a solid deterministic farm-telemetry core built in **Go Fiber (`infosys/api`, 17,762 LOC)** and **SvelteKit 2 / TypeScript (`infosys/web`, 13,091 LOC across 46 files)** backed by **Supabase PostgreSQL**, **OpenWeatherMap + Open-Meteo 7-day weather forecasts**, an **embedded Random Forest soil-moisture predictor (`soil_moisture_horizon.json`)**, an **interactive Rust-compiled WASM 3D terrain engine (`verdant_3d.wasm`)**, and a **Farm Brief + deterministic copilot**.

However, Verdant is **not yet an end-to-end agricultural intelligence platform**. Core AI infrastructure — persistent multi-thread conversations, hybrid agricultural RAG & verified knowledge corpus, multimodal disease/pest vision, tool-executing agent confirmations, FAO-56 Penman–Monteith + paddy water modeling, crop selection/rotation/lifecycle engines, nutrient/fertilizer calculators, Tamil language parity, and offline Service Worker + IndexedDB sync — is either partially wired or unimplemented.

| Component / Capability | Classification | Observed Implementation & Evidence |
| :--- | :--- | :--- |
| **Go Fiber API Core & Routing** | **Working** | `infosys/api/cmd/server/main.go`, `router.go` (40+ REST + WS routes on `:8004`) |
| **SvelteKit Web + Mobile PWA Shell** | **Working** | `infosys/web` (SSR + SPA build, Tailwind v4, ECharts 5.5.1, `verdant_3d.wasm` 2.5 KB, responsive `320px–1440px`) |
| **Weather Ingestion (7-Day Rain/Forecast)** | **Working** | `infosys/api/internal/services/weather.go` (OpenWeatherMap + live Open-Meteo 7-day extension & fallback); Fields 1–3 lack GPS coords (`No location`) |
| **Supabase Auth & JWKS Verification** | **Working** | `infosys/api/internal/auth/jwks.go` (RS256/ES256 JWKS) + `auth.go` proxy; relies on dev `demo-token` bypass when `APP_ENV=development` |
| **Farm Brief & Timeline** | **Working** | `services/brief.go` (`farm_brief_preferences`, `farm_timeline_events`, `farm_brief_snapshots` tables) |
| **Conversational UI & History Persistence** | **Broken** | `ai/orchestrator.go` stores sessions only in process-local RAM (`map[string]*SessionState` with **2h TTL**); zero DB conversation tables; no multi-thread switcher/search |
| **LLM Integration (Sarvam Cloud / Ollama)** | **Partially working** | `ai/providers.go` implements Sarvam Cloud & Ollama callers (`llama3.2:latest`, `mashriram/sarvam-1:latest`), but currently `sarvam_cloud_configured: false`, `ollama_online: false`; every chat falls back to `deterministic_agronomic_engine` after ~3.8s timeout/connection probes |
| **Intent Router & Read Tools** | **Partially working** | `ai/orchestrator.go` + `ai/tools.go` implement keyword/script routing (`en`, `hi`, `kn`) and 25 read-only tools; write tools (`ActionCard`) lack backend execution, confirmation ledger, and audit logging |
| **Agricultural Knowledge Base & RAG** | **Not implemented** | Zero knowledge tables, zero `pgvector`/`pg_trgm` PostgreSQL extensions, zero ingestion pipeline, zero citation grounding |
| **Irrigation Science (FAO-56 & Paddy)** | **Partially working** | `services/agronomy.go` implements Hargreaves–Samani ET₀ (temp-only) and SCS effective rain across 8 static crops & 5 soils; does **not** compute Penman–Monteith ET₀ or paddy ponding/percolation |
| **ML Soil Moisture Forecasting** | **Broken (Promotion Flaw)** | Embedded `soil_moisture_horizon.json` (300 trees, `fields_in_training: ["4"]`) passed validation on Rice alone (`1.52%` vs `1.78%` persistence MAE), yet scored **test MAE `11.57%` (`R² = -0.42`, Ragi MAE `35.31%`) vs Persistence MAE `2.96%` (`R² = 0.93`)** |
| **Multimodal Vision (Disease/Pest/Soil)** | **Not implemented** | No image upload endpoint, no Supabase Storage integration/signed URLs, no blur/lighting QA, no CV/VLM pipeline |
| **Crop Selection, Lifecycle & Rotation** | **Not implemented** | Only flat `crop_type`, `growth_stage`, `sowing_date` strings on `fields`; no suitability engine, empty-plot recommender, or crop calendars |
| **Soil Lab & Fertilizer Calculations** | **Not implemented** | No `soil_analyses` table (`pH`, `EC`, `OC`, `N/P/K`), no nutrient-to-product commercial converter |
| **Multilingual Support (Tamil `ta`)** | **Partially working** | `auth.go` accepts `ta`, but `DetectLanguage`, `voice/hub.go`, `brief_i18n.go`, and `web/src/lib/i18n.ts` only cover `en`, `hi`, `kn` |
| **Database RLS & Tenant Isolation** | **Partially working** | All 15 tables have `relrowsecurity = true`, **but only 3 (`fields`, `profiles`, `sensor_readings`) have `pg_policies`**; 12 tables lack RLS policies and depend strictly on Go SQL `WHERE user_id = $1::uuid` filters |
| **Rate Limiting & AI Security** | **Broken / Partial** | `ratelimit.go` checks exact `limits[c.Path()]`, so prefix entries like `"/api/v1/copilot/"` in `main.go` **never match** `/api/v1/copilot/chat`; no prompt-injection classifier, no audit log table |
| **Mobile Offline Support** | **Partially working** | `web/src/lib/api.ts` falls back to `localStorage` GET cache only (~5 MB sync quota); zero Service Worker, zero IndexedDB, zero offline mutation/task sync queue |
| **Automated AI / Security Eval Suite** | **Not implemented** | Strong multilingual & brief Go unit tests exist (`ai`, `services`, `ml`), but zero 500-question agronomy benchmark, zero RAG/vision metrics, zero automated security/RLS tests |

---

## 2. Current System Architecture Audit

### 2.1 Codebase Layout & Tech Stack
- **Primary Backend (`infosys/api`)**: Go 1.x Fiber v2 (`17,762 LOC` across Go & SQL files). Handles auth/JWT (`internal/auth`), PostgreSQL (`internal/database`, `pgx/v5/pgxpool`), domain services (`internal/services`), ML inference (`internal/ml`), AI orchestration (`internal/ai`), and WebSocket voice (`internal/voice`).
- **Frontend (`infosys/web`)**: SvelteKit 2.6 + Svelte 5 + Tailwind CSS v4 + Apache ECharts `5.5.1` + Lucide icons + custom `#![no_std]` Rust WASM 3D geometry/rain engine (`wasm-src/verdant_3d.rs` -> `static/wasm/verdant_3d.wasm`). Server route `src/routes/api/sarvam-chat/+server.ts` proxies chat requests with hardcoded `http://127.0.0.1:8004/api/v1/copilot/chat`.
- **Legacy Backend (`infosys/backend`)**: Older Python FastAPI + SQLAlchemy + Alembic tree (`alembic_version` still in PostgreSQL). Not started by `start.sh` or `Makefile`. Risk of schema/logic drift if left unarchived.
- **ML Scripts & Training Artifacts (`infosys/*.py`, `infosys/runs/`)**: `train_arnesano.py`, `experiment_v2.py`, `expirement_v3.py`, `diagnose_arnesano.py`, `seed_replay.py`, `runs/arnesano_v1/`, `runs/production_evaluation_report.json`. No running Python inference service (`ml`, `vision`, `rag`).

### 2.2 AI Capabilities & Chatbot Audit (`internal/ai`, `internal/voice`)
- **Request Handling (`orchestrator.go:165–370`)**:
  - Resolves language (`hi` Devanagari, `kn` Kannada unicode ranges, else requested `en`), handles phonetic ASR clarifications (`DetectSpeechClarification` checks 3 hardcoded English phrases or `asrConf < 0.65`), and extracts field context (`ResolveFieldReferences`, `planToolsForQuestion`).
  - Executes read-only allowlisted tools (`tools.go`, 25 keys), summarizes farm decisions (`buildEvidenceJSON`), constructs system prompt (`buildSystemPrompt`), and appends at most the **last 4 turns** from in-memory `SessionState.Turns`.
  - **LLM Cascade (`providers.go:38–80`)**: Tries Sarvam Cloud (`12s` timeout) -> Ollama primary `llama3.2:latest` (`14s` timeout) -> Ollama secondary `mashriram/sarvam-1:latest` (`14s` timeout). Because `SARVAM_API_KEY` is unset and local Ollama (`127.0.0.1:11434`) is offline, every request fails the LLM cascade and triggers `BuildDeterministicResponse` (`fallback_activated: true`), explaining observed **`3,823 ms` average latency**.
  - **Grounding Validation (`validateGrounding`)**: Only checks superficial numeric/markdown constraints via `sanitizeMarkdownAndLinks`; lacks structured JSON schema validation, citation verification, and prompt-injection defense.
- **Voice (`voice/hub.go`)**: Manages ephemeral `30m` WebSocket sessions in RAM (`mu sync.Mutex`). `GeminiAPIKey`, `OpenAIAPIKey`, and `SarvamAPIKey` are unset, defaulting to `verdant_local_streaming`. Tamil (`ta`) is unsupported.

### 2.3 ML & Irrigation Modeling Audit (`internal/ml`, `internal/services`)
- **Agronomy (`services/agronomy.go`)**:
  - Computes ET₀ using **Hargreaves–Samani** (`HargreavesET0`, temperature min/max + extraterrestrial radiation only), omitting humidity, wind speed (`wind_speed` is fetched from weather APIs but unused in ET₀!), and solar radiation/net radiation equations of **FAO-56 Penman–Monteith**.
  - Static lookup tables contain **only 8 crops** (`rice`, `wheat`, `maize`, `cotton`, `sugarcane`, `tomato`, `ragi`, plus generic fallback) and **5 soil classes** (`sandy`, `red`, `loamy`, `black`, `clay`).
  - **Rice Gap**: `cropParametersByName["rice"]` includes a prose warning (*"deficit scheduling is not usual"*), yet irrigation math still computes upland volumetric depletion (`(target - current)/100 * rootMM`) without flooded ponding depth, percolation, or levee drainage.
- **Embedded ML (`internal/ml/forest.go`, `artifacts/soil_moisture_horizon.json`)**:
  - Contains 300 trees (`RandomForestRegressor`, 47 engineered features).
  - **Critical Scientific Finding**: Metadata reveals `fields_in_training: ["4"]` (Rice only, 387 training rows). It beat persistence on validation (`1.52%` vs `1.78%`) and passed `minimum_production_requirements` (`meets_requirements: true`), yet **failed severely on the held-out multi-crop test set (`n=129`)**: Random Forest **MAE `11.57%`, RMSE `17.77%`, `R² = -0.42`** (Ragi **MAE `35.31%`**) compared to simple Persistence **MAE `2.96%`, RMSE `3.89%`, `R² = 0.9319`**.
  - Separately, `runs/production_evaluation_report.json` (`Arnesano` 5-sector dataset, `33,259` raw rows/sector with heavy `~62%–96%` missing/flatline dropout) shows chronological `xgboost` MAE `3.84%` vs `persistence` `3.21%` (negative skill `-0.1957`). The deployed `soil_moisture_horizon.json` should be demoted to `provisional` / blocked behind multi-field skill gates.

### 2.4 Database Schema & Gaps (Live PostgreSQL Introspection)
- **Existing Tables (15)**: `profiles` (3), `fields` (6), `sensors` (5), `sensor_readings` (1,011), `weather_records` (375), `irrigation_predictions` (249), `irrigation_schedules` (48), `irrigation_events` (32), `alerts` (0), `farm_brief_snapshots` (12), `farm_timeline_events` (55), `farmer_brief_preferences` (1), `farmer_irrigation_preferences` (1), `field_irrigation_settings` (1), `alembic_version` (1).
- **Missing Extensions**: Only `pg_stat_statements`, `pgcrypto`, `plpgsql`, `supabase_vault`, `uuid-ossp` are installed. **`vector` (`pgvector`) and `pg_trgm` are missing.**
- **Critical Schema Gaps**:
  1. **No Conversation / Memory Tables**: Missing `conversations`, `messages`, `message_attachments`, `conversation_context`, `conversation_summaries`, `conversation_events`, and `farmer_memory`.
  2. **No Knowledge / RAG Tables**: Missing `knowledge_sources`, `knowledge_records`, `knowledge_chunks` (with vector + TSVECTOR GIN index), and `ai_citations`.
  3. **No Agricultural Domain Tables**: Missing `soil_analyses` (pH, EC, OC, N/P/K/micronutrients), `crop_cycles` & `crop_rotation_history`, `crop_catalog` / `crop_calendars`, `diagnoses` / `field_observations`, `farm_tasks` & `reminders`, `fertilizer_plans`, `farm_economics` / expenses, and `field_geometries` (GeoJSON boundaries).
  4. **No AI Execution / Security Ledger**: Missing `tool_confirmations` and `ai_audit_logs`.
  5. **Coordinate Gaps**: `fields` IDs `1`, `2`, `3` have `latitude = NULL, longitude = NULL`, causing `no_location` weather gaps unless coordinates or farm defaults are supplied.

### 2.5 Security & Vulnerability Audit
1. **RLS Policy Inconsistency (High)**: All 15 tables have `relrowsecurity = true`, but `pg_policies` defines policies on **only 3 tables** (`fields`, `profiles`, `sensor_readings`). The remaining 12 tables deny all non-superuser Supabase PostgREST queries while relying solely on Go API manual `WHERE user_id = ...` clauses.
2. **Broken Path-Specific Rate Limiting (Medium)**: `main.go:94–100` configures `ratelimit.Middleware` rules keyed as `"/api/v1/copilot/"`, `"/api/v1/sensors/"`, `"/api/v1/fields/"`. Because `ratelimit.go:30` does an **exact map lookup (`limits[c.Path()]`)** rather than prefix matching, none of the routes like `/api/v1/copilot/chat` actually receive stricter limits (they silently fall through to `180 req/min` per IP). Also, the `buckets` map in `ratelimit.go` has no eviction sweep for stale IP keys (slow memory leak under IP scan).
3. **Dev Auth Bypass Risk (High if misconfigured)**: `middleware.go:94` accepts `demo-token` whenever `APP_ENV == "development"`, fetching `LIMIT 1` profile from Postgres. Startup guards must prevent running non-localhost deployments with `APP_ENV != "production"`.
4. **Hardcoded SSR Proxy Target (`sarvam-chat/+server.ts:4`)**: `BACKEND_URL = 'http://127.0.0.1:8004/api/v1/copilot/chat'` fails in multi-container/separate-host deployments unless externalized to runtime env (`API_BASE_URL`).
5. **Unbounded File/Image Surface**: No image validation, MIME/magic-byte inspection, EXIF stripping, size caps, Supabase Storage signed URLs, or multimodal prompt-injection sanitization exist yet because image upload is not implemented.
6. **Direct Provider Secrets**: `.env` holds `SUPABASE_SERVICE_ROLE_KEY` and `DATABASE_URL` cleanly isolated from `infosys/web/` (no client-side secret leakage found in `infosys/web/src`).

---

## 3. Baseline Performance & Test Benchmarks (Measured 2026-11-29)

### 3.1 Build & Automated Tests
- **Go Unit Tests (`cd infosys/api && go test -v ./...`)**: **PASS** (`verdant/api/internal/ai`, `api`, `ml` [40/40 sklearn RF fixtures 0.0 error], `services` [incl. `TestOpenMeteoFallbackProvides7DayForecastAndSlotAliases`]).
- **Frontend Production Build (`cd infosys/web && npm run build`)**: **PASS** (`vite build` SSR + client completed in `17.18s–20.91s`; Vite output clean; WASM binary `static/wasm/verdant_3d.wasm` = `2.5 KB`).
- **End-to-End API Integration (`python3 test_stack.py`)**: **PASS** (`13/13` endpoints returned `HTTP 200`).

### 3.2 Database & Live API Latencies (`http://127.0.0.1:8004`, 3-run averages over remote Supabase IPv4 Session Pooler)

| Endpoint / Query | Status | Run Latencies (ms) | Average (ms) | Root Cause / Observation |
| :--- | :---: | :---: | :---: | :--- |
| `psql` simple `SELECT count(*)` | OK | `101.2`, `103.0`, `102.6` | **~102.2 ms** | Remote TLS round-trip (`aws-0-ap-southeast-1.pooler.supabase.com:5432`) dominates multi-query handlers |
| `GET /health` | 200 | `13.2`, `0.8`, `0.5` | **4.8 ms** | Pure Go response |
| `GET /api/v1/auth/me` | 200 | `201.8`, `102.7`, `101.8` | **135.4 ms** | Uncached per-request `profiles` query |
| `GET /api/v1/fields` | 200 | `307.8`, `204.6`, `204.4` | **238.9 ms** | Sequential auth + field query (2 DB RTTs) |
| `GET /api/v1/weather/forecast/4` | 200 | `203.3`, `204.9`, `204.4` | **204.2 ms** | In-memory forecast cache hit after auth + field check |
| `GET /api/v1/brief/today?lang=en` | 200 | `410.5`, `306.4`, `307.9` | **341.6 ms** | Snapshot hit after 3 sequential DB lookups |
| `GET /api/v1/ml/models/status` | 200 | `409.8`, `321.5`, `293.2` | **341.5 ms** | Recomputes dataset stats live from `sensor_readings` |
| `GET /api/v1/decision/farm` | 200 | `1229.1`, `820.3`, `921.0` | **990.1 ms** | Fan-out queries per field without batched SQL joins (`N+1` queries across 6 fields * ~102 ms RTT) |
| `POST /api/v1/copilot/chat` | 200 | `3953.6`, `3728.8`, `3787.6` | **3823.3 ms** | Sequential tool queries + failed Sarvam/Ollama probes before deterministic fallback |

### 3.3 Mobile Web Baseline (Headless Chromium Verification)
- **Viewports Checked**: `1440x900` (Desktop), `390x844` (Mobile), `320x640` (Low-end Android).
- **Overflow / Errors**: `scrollWidth <= innerWidth` (`overflowX: false` across all tested routes); `0` console exceptions; `0` HTTP `>= 400` responses; WASM 3D canvas active (`822x250` hero, `118x114` priority card).
- **Remaining Mobile Bottlenecks**: No Service Worker pre-caching (`app-shell` requires network or browser HTTP cache), no IndexedDB for large history/offline task queues, and unbatched `/decision/farm` (`~1.0s` backend wait) slows initial cold paint over 3G/4G networks.
