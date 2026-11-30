# Verdant AI — Master Implementation Plan (Phases 1–7)

This roadmap sequences execution incrementally from Phase 0 onward without big-bang rewrites. Each stage requires automated tests and documentation updates before progression.

---

## Dependency & Risk Overview

| Prerequisite / Dependency | Current State | Impact on Plan |
| :--- | :--- | :--- |
| `pgvector` & `pg_trgm` on Supabase Postgres | **Not installed** | Required before Phase 1 vector indexing (`knowledge_chunks`); fallback BM25 TSVECTOR works immediately in Postgres if extension enablement requires dashboard privilege |
| LLM Provider Credentials (`SARVAM_API_KEY`, local `Ollama` models, `GEMINI_API_KEY`) | **Offline / Unset** | Deterministic engine and code pipelines build & test without keys, but live multilingual LLM reasoning & cloud speech require configured runtime credentials or local Ollama pull |
| Vision Training/Eval Datasets (PlantVillage/PlantDoc/IP102 + field photos) | **Not downloaded** | Phase 5 vision benchmarks & inference models depend on downloading licensed evaluation subsets |
| Remote Supabase Pooler Latency (`~102 ms` RTT) | **Active** | Requires SQL batching + optional local Redis before high-frequency RAG/chat workflows scale |

---

## Phase 1 — Agricultural Knowledge Infrastructure & Hybrid RAG
**Objective:** Build verifiable, region- and crop-scoped agricultural retrieval without hallucinated citations.

- **Stage 1.1 — Knowledge DB Schema & Search API (`infosys/api`)**
  - Migration `002_knowledge_base.sql` adding `knowledge_sources`, `knowledge_records`, `knowledge_chunks`, and `ai_citations` (enabling `vector` + `pg_trgm` or TSVECTOR GIN fallback).
  - Go search endpoint `POST /api/v1/knowledge/search` with strict domain, crop, growth-stage, and region filters.
- **Stage 1.2 — Ingestion ETL Service (`services/agri-knowledge/`)**
  - Python ingestion pipeline supporting structured JSON, CSV, HTML, and PDF parsing + table extraction + license gate + chunking + deduplication.
  - Seed initial verified crop/soil/water/pathology corpus for Tamil Nadu / Karnataka / Indian crops (`Rice`, `Tomato`, `Cotton`, `Sugarcane`, `Ragi`, `Maize`, `Wheat`, `Groundnut`, `Banana`, `Pulses`).
- **Stage 1.3 — Hybrid RAG + Citations + Initial Eval Subset**
  - Combine dense vector similarity + Postgres BM25 full-text + Reciprocal Rank Fusion (RRF).
  - Update AI responses to tag claims as `verified_source`, `general_knowledge`, or `model_inference`.
  - **Exit Gate:** Retrieval precision/recall unit suite passes on initial verified agronomy corpus; zero unverified citations emitted.

## Phase 2 — Persistent Conversations, Farmer Memory & Context Retrieval
**Objective:** Replace the volatile 2-hour RAM chat map with cross-device persistent threads and verified farmer memory.

- **Stage 2.1 — Conversation & Memory Migrations (`infosys/api`)**
  - Add `conversations`, `messages`, `message_attachments`, `conversation_context`, `conversation_summaries`, `conversation_events`, `farmer_memory_facts`, plus missing RLS policies on all existing public tables.
  - Add profile context fields (`water_source`, `daily_water_budget_litres`, `farming_practice`).
- **Stage 2.2 — Go Conversation APIs & Summarization**
  - Implement CRUD endpoints (`/api/v1/conversations/*`, message pagination, search, rename, archive, delete, regenerate with `parent_message_id`, export JSON/Markdown, SSE streaming).
  - Move `ai/orchestrator.go` from in-memory `sessions` map to transactional Postgres persistence + rolling context summaries (`>= 6` turns) + strict memory provenance (never promote unverified AI guesses).
- **Stage 2.3 — Structured Chat UI & Thread Sidebar (`infosys/web`)**
  - Upgrade `SarvamAssistant.svelte` (or dedicated `/chat` + drawer) with multi-conversation thread list, search, message regeneration, attachment previews, and versioned structured response cards (`irrigation_plan`, `field_status`, `weather_forecast`, `rainfall_chart`).
  - Fix `api/sarvam-chat/+server.ts` hardcoded URL & `ratelimit.go` path prefix matching.
- **Exit Gate:** Closing browser / restarting Go server preserves full conversation history and context weeks later; multi-tenant RLS & unit tests pass (`Scenario 16, 17, 18, 23, 24`).

## Phase 3 — Request Router, Agent Tools & Action Approval Engine
**Objective:** Enable Verdant to perform real, safe, audited farm operations after farmer confirmation.

- **Stage 3.1 — Backend Cost-Aware Router & Tool Execution**
  - Refactor `ai/orchestrator.go` into explicit Stage-1 fast intent/entity classifier (`telemetry_fast_path` vs `rag_agronomy` vs `agent_action`) and eliminate blind Ollama/Sarvam retry delays when offline.
  - Add `farm_tasks` + `tool_confirmations` + `ai_audit_logs` tables and API endpoints (`/api/v1/tasks`, `/api/v1/agent/confirm`, `/api/v1/agent/reject`).
- **Stage 3.2 — Validated Write Tools & Confirmation Cards**
  - Implement JSON-schema-validated tools (`create_farm_task`, `create_reminder`, `create_watering_plan`, `save_field_observation`, `update_crop_stage`, `generate_farm_report`).
  - Add interactive confirmation cards in Svelte UI so proposed writes never execute until confirmed (`idempotency_key` enforced).
- **Exit Gate:** Prompt-injection tests cannot bypass authorization or execute unconfirmed writes (`Scenario 18, 19`).

## Phase 4 — Irrigation Science, Soil/Fertilizer, Crop Planning & ML Retraining
**Objective:** Deliver agronomic precision across irrigation, soil fertility, crop selection, and honest forecasting.

- **Stage 4.1 — SQL Batching & Agronomy Engine Upgrade (`infosys/api`)**
  - Optimize `EvaluateFarmDecisions` (`~990 ms -> < 250 ms`) via batched PostgreSQL queries (`ANY($1::int[])`).
  - Implement full **FAO-56 Penman–Monteith ET₀** + dedicated **Rice Paddy water balance** (ponding, percolation) + sensor anomaly/flatline/unit/duplicate quarantine rules.
- **Stage 4.2 — Soil, Nutrient & Fertilizer Calculator + Crop Recommender**
  - Add `soil_analyses` & `crop_cycles` CRUD + deterministic NPK-to-commercial-fertilizer calculator (`Urea`, `DAP`, `MOP`, `SSP`, organic compost conversions).
  - Build constraint-based Crop Recommender (empty plot, crop rotation, seasonal/water/soil match) and stage-aware Crop Lifecycle Calendar.
- **Stage 4.3 — Honest ML Pipeline Retraining (`ml/irrigation/`)**
  - Demote buggy Rice-only `soil_moisture_horizon.json` (`R² = -0.42`) until multi-crop XGBoost/LightGBM beats persistence across **all held-out crops & chronological splits**.
- **Exit Gate:** Agronomic unit test suite validates Penman–Monteith, paddy vs upland water balance, fertilizer stoichiometry, and stale-sensor quarantine (`Scenario 4, 9, 10, 11, 12`).

## Phase 5 — Multimodal Vision & Tamil/Multilingual Voice AI
**Objective:** Enable leaf/pest/soil photo diagnosis and seamless 4-language (`en`, `hi`, `kn`, `ta`) voice assistance.

- **Stage 5.1 — Secure Photo Uploads & Quality Gate**
  - Configure private Supabase Storage bucket + signed URLs in Go (`MAX 8 MB`, magic-byte validation, EXIF strip).
  - Python `vision/` quality gate (blur/brightness/resolution check) + Plant Disease / Pest CV + VLM diagnostic explainer with explicit `"Insufficient evidence"` outcome.
- **Stage 5.2 — Tamil Parity & Speech Pipeline**
  - Complete `ta` translations in `web/src/lib/i18n.ts`, `brief_i18n.go`, `ai/orchestrator.go`, `ai/providers.go`, and `voice/hub.go`.
  - Add voice confirmation safeguard for state-changing commands (`Scenario 13, 14, 15`).
- **Exit Gate:** Vision rejects blurry/non-plant photos accurately; Tamil & Tanglish queries pass automated tests.

## Phase 5B — Milestone 1: Sensor Data Ingestion & Weather Snapshot Integration
**Objective:** Complete multi-source sensor ingestion, raw-vs-cleaned separation, and zero-leakage weather forecast snapshots.

- **Stage 5B.1 — Sensor Ingestion & Validation (`infosys/api`)**
  - Support MQTT IoT ingestion, REST ingestion, manual entry, and historical CSV import across multiple sensors/fields per farmer (`reading_id`, `farmer_id`, `farm_id`, `field_id`, `sensor_id`, server-validated UTC timestamps, `measurement_unit`, `data_quality_status`, `ingestion_source`).
  - Persist raw readings separately from cleaned/derived values (`sensor_devices`, `sensor_readings`, calibration tracking, unit normalization, missing vs invalid vs offline vs delayed vs stale classification).
- **Stage 5B.2 — Weather Snapshots & TimescaleDB Audit (`infosys/api`)**
  - Evaluate Tomorrow.io + regional weather sources alongside OpenWeatherMap; retrieve temperature (min/max), humidity, rainfall amount/probability, wind speed/direction, solar radiation, cloud cover, and ET₀.
  - Persist `weather_observations` and point-in-time `weather_forecast_snapshots` (never training historical models on future-observed weather); benchmark PostgreSQL vs TimescaleDB.
- **Exit Gate:** All 10 Milestone 1 acceptance tests pass; documented in `docs/ai/MILESTONE_1_SENSOR_WEATHER.md`.

## Phase 6A — Milestone 2: Multi-Input Irrigation ML, Schedule Optimizer & FastAPI Serving
**Objective:** Build, benchmark, track, optimize, and serve multi-input ML models alongside Go backend integration.

- **Stage 6A.1 — Unified Dataset & Reusable Feature Engineering (`services/` / `infosys/backend`)**
  - Time-aligned 4-category samples (`Soil Moisture Intelligence`, `Weather Forecast Snapshots`, `Crop Growth Stage & Kc`, `Historical Irrigation Usage`) keeping synthetic/research data strictly separated from real labeled observations.
  - Versioned feature engineering (`v1`/`v2`) producing Targets A (volume mm/L), B (timing/window), C (duration when flow rate known), and D (6h/12h/24h/48h water demand); documented in `docs/ai/DATASET_SPECIFICATION.md` & `docs/ai/FEATURE_ENGINEERING.md`.
- **Stage 6A.2 — Multi-Model Training, MLflow Registry & Schedule Optimizer**
  - Train & compare Baselines (Persistence, Moving-Avg, FAO-56, Linear), Random Forest, XGBoost/LightGBM/CatBoost, LSTM, and GRU on leakage-free chronological + field-wise splits; record actual MAE/RMSE/timing/inference/memory metrics in `docs/ai/MODEL_EVALUATION_REPORT.md` & `docs/ai/MLFLOW_MODEL_LIFECYCLE.md`.
  - Implement deterministic **Irrigation Schedule Optimizer** (`docs/ai/IRRIGATION_OPTIMIZER.md`) enforcing agronomic/rainfall/hydraulic constraints and preserving model prediction separately from final recommendation.
- **Stage 6A.3 — FastAPI Model Serving & Verdant Go Integration (`docs/ai/ML_SERVING_API.md`, `MILESTONE_2_IRRIGATION_ML.md`)**
  - Expose authenticated FastAPI endpoints (`POST /api/v1/irrigation/{predict,schedule,forecast}`, `GET /api/v1/models/{status,metrics}`, `GET /api/v1/irrigation/predictions/{prediction_id}`) integrated end-to-end with Go auth/ownership checks, farmer confirmation/rejection tracking, and all 15 acceptance scenarios.

## Phase 6B — Offline PWA, Security Hardening, Evaluation Suite & Deployment
**Objective:** Make Verdant fast and resilient on low-end Android devices and pass all 25 regression scenarios + 500-question benchmark.

- **Stage 6.1 — Service Worker & IndexedDB (`infosys/web`)**
  - Implement VitePWA / manual Service Worker app-shell caching + IndexedDB (`verdant-idb`) queue for offline soil readings, watering logs, and draft chats.
- **Stage 6.2 — Security & Startup Hardening**
  - Block production boot if `APP_ENV=development` or JWT secret missing on non-local binds; add containerization (`Dockerfile`, `docker-compose.yml`), CI test workflow, and Prometheus/JSON metrics.
- **Stage 6.3 — 500-Question Benchmark & 25 Mandatory Scenarios (`tests/`)**
  - Create and run the 500-question agricultural evaluation harness (`tests/ai/`) and 25 E2E regression tests (`tests/integration/`, `tests/security/`).
- **Exit Gate:** All 25 mandatory scenarios pass; security & latency budgets met.

## Phase 7 — Continuous Evaluation & Model Operations
**Objective:** Ongoing dataset feedback, drift monitoring, and knowledge base updates.
- Consented farmer outcome tracking (`did the watering/diagnosis help?`), periodic ML drift checks, knowledge-source freshness audits, and scheduled re-benchmarking.
