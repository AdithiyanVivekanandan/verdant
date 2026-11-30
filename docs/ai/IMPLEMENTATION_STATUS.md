# Verdant AI — Implementation Status Tracker

**Last Updated:** 2026-11-29  
**Current Active Phase:** Phase 4 Complete -> Ready for Phase 5 (`Multimodal Vision & Tamil/Multilingual Voice AI`)  

**Status Legend:** `Not started` · `In progress` · `Implemented` · `Tested` · `Blocked` · `Requires expert validation`

---

## Phase Overview

| Phase | Scope Summary | Status | Blocking Dependencies / Notes |
| :--- | :--- | :--- | :--- |
| **Phase 0** | Complete repository audit, baseline tests, DB/API benchmarks, target system design & plan | **Tested** | Completed cleanly (`ARCHITECTURE_AUDIT.md`, `SYSTEM_DESIGN.md`, `IMPLEMENTATION_PLAN.md`) |
| **Phase 1** | Agricultural knowledge schemas, ETL ingestion pipeline (`services/agri-knowledge`), hybrid RAG & citations | **Tested** | Enabled `pgvector` (`0.8.2`), `pg_trgm`, `unaccent`; 6 sources / 15 records / 35 chunks indexed; `Recall@1=0.90`, `Recall@3=1.00`; search + copilot APIs live |
| **Phase 2** | Persistent conversations DB, farmer memory, context retrieval, cross-device sync & Chat UI upgrade | **Tested** | `003_conversations_memory.sql` applied; RLS enabled across all 25 application tables; `/api/v1/conversations` + SSE `/stream` + `/regenerate` + `/export` + `/api/v1/memory` + `/chat` verified live |
| **Phase 3** | Cost-aware intent router, write tool registry, action confirmation engine & AI audit logs | **Tested** | `004_phase3_tasks_confirmations_audit.sql` applied (28/28 RLS app tables); Stage-1 router + fast-fail circuit breaker (`ai/router.go`, `providers.go`), 6 write tools + confirmation/audit ledger (`services/agent_tools.go`, `api/agent.go`), interactive confirmation & Tasks drawer UI verified |
| **Phase 4** | FAO-56 Penman–Monteith, Rice water balance, SQL batching (`N+1` fix), Crop Selection/Lifecycle, Fertilizer Engine & ML retraining | **Tested** | Batched `EvaluateFarmDecisions` (`ANY($1::int[])`, `819 ms` unit / `1126 ms` warm API), FAO-56 PM Eq.6 + Hargreaves fallback, Rice paddy percolation balance, sensor quarantine gates, `005_phase4_agronomy_soil_crops.sql` (30/30 RLS app tables), Urea/DAP/MOP stoichiometry (`requires_expert_validation=true`), crop recommender, & honest ML gate (`ml_phase4_benchmark.json`: negative-skill models demoted to `baseline_only`) |
| **Phase 5** | Photo storage/signed URLs, vision QA + pathology diagnosis, Tamil (`ta`) UI & voice parity | **In progress** | Active phase |
| **Phase 5B (M1)** | Milestone 1: MQTT/REST/CSV sensor ingestion, raw-vs-cleaned validation, weather forecast snapshots & TimescaleDB audit | **Not started** | Scheduled directly after Phase 5 |
| **Phase 6A (M2)** | Milestone 2: Multi-input 4-category ML pipeline (RF/XGB/LGBM/LSTM/GRU), deterministic schedule optimizer, FastAPI serving & MLflow | **Not started** | Depends on Phase 5B forecast snapshots |
| **Phase 6B** | Service Worker + IndexedDB offline queue, security startup guards, `500+` agri eval + 25 scenario tests | **Not started** | LLM benchmark & voice cloud evals require live credentials (`SARVAM_API_KEY` / local `Ollama`) |
| **Phase 7** | Consented feedback loop, outcome tracking & drift monitoring | **Not started** | Post-Phase 6B operationalization |

---

## Detailed Task Breakdown

### Phase 0 — Repository Audit & Architecture
| ID | Deliverable / Task | Status | Verification Evidence |
| :--- | :--- | :--- | :--- |
| P0-1 | Full codebase inspection (`api`, `web`, `backend`, `ml`, `dataset`, `runs`) | **Tested** | Audited 17,762 Go/SQL LOC + 13,091 Svelte/TS LOC + live Postgres schema |
| P0-2 | Baseline tests (`go test -v ./...`, `npm run build`, `test_stack.py`) & timings | **Tested** | Passed & benchmarked in `ARCHITECTURE_AUDIT.md` |
| P0-3 | Author `ARCHITECTURE_AUDIT.md`, `SYSTEM_DESIGN.md`, `IMPLEMENTATION_PLAN.md`, `IMPLEMENTATION_STATUS.md` | **Implemented** | Saved in `docs/ai/` |

### Phase 1 — Agricultural Knowledge Infrastructure
| ID | Task | Status | Target Files / Modules & Verification |
| :--- | :--- | :--- | :--- |
| P1-1 | Knowledge DB migration (`vector`, `pg_trgm`, `unaccent`, `knowledge_sources`, `knowledge_records`, `knowledge_chunks`, `ai_citations` + RLS) | **Tested** | Applied live via `psql` & `002_knowledge_base.sql` embedded in `database/migrate.go` |
| P1-2 | Structured knowledge ETL pipeline (`services/agri-knowledge/`) with PDF+OCR/HTML+tables/CSV/JSON parsers & license gate | **Tested** | `7/7` Python `unittest` cases pass; upserted `india_tn_kar_agronomy.json` (6 sources, 15 records, 35 chunks) |
| P1-3 | Hybrid vector (`pgvector` HNSW) + BM25 + trigram RRF search & AI orchestrator citation grounding | **Tested** | `services/knowledge.go`, `api/knowledge.go`, `ai/orchestrator.go`; `TestHybridRAGBenchmarkAgainstLiveKnowledgeBase` (`n=10`, `Recall@1=0.90`, `Recall@3=1.00`) |

### Phase 2 — Farm-Aware AI & Persistent Conversations
| ID | Task | Status | Target Files / Modules |
| :--- | :--- | :--- | :--- |
| P2-1 | RLS policy completion across all remaining tables + conversation/memory migrations | **Tested** | `003_conversations_memory.sql`, `database/migrate.go`, `models/profile.go`; 25/25 application tables with RLS policies verified via `psql` |
| P2-2 | Conversation CRUD, pagination, summaries, search, regenerate, SSE streaming, verified Farmer Memory & ratelimit prefix fix | **Tested** | `services/conversations.go`, `api/conversations.go`, `ai/orchestrator.go`, `ratelimit/ratelimit.go`; Go tests + live HTTP/SSE/Memory E2E script passed |
| P2-3 | Multi-thread `/chat` workspace, Verified Farm Memory panel, thread restoration in `SarvamAssistant` & `/api/sarvam-chat` env fix | **Tested** | `routes/chat/+page.svelte`, `SarvamAssistant.svelte`, `routes/api/sarvam-chat/+server.ts`, `AppSidebar.svelte`, `MobileNavigation.svelte`; Vite build & Chromium desktop/mobile (`390px`/`320px`) clean |

### Phase 3 — Request Router, Agent Tools & Action Approval Engine
| ID | Task | Status | Target Files / Modules |
| :--- | :--- | :--- | :--- |
| P3-1 | Cost-aware Stage-1 router, prompt-injection policy guard & Sarvam/Ollama circuit breaker | **Tested** | `infosys/api/internal/ai/router.go`, `providers.go`, `orchestrator.go`, `router_test.go` |
| P3-2 | `farm_tasks`, `tool_confirmations`, `ai_audit_logs` migration (RLS), schema-validated write tools & `/api/v1/tasks` + `/api/v1/agent/{confirm,reject,audit}` | **Tested** | `004_phase3_tasks_confirmations_audit.sql`, `services/agent_tools.go`, `api/agent.go`, `agent_tools_test.go` |
| P3-3 | Interactive confirmation/cancellation cards & Farm Tasks drawer UI | **Tested** | `infosys/web/src/routes/chat/+page.svelte`, `SarvamAssistant.svelte`, `types.ts` |

### Phase 4 — Irrigation Science, Soil/Fertilizer, Crop Planning & ML Retraining
| ID | Task | Status | Target Files / Modules |
| :--- | :--- | :--- | :--- |
| P4-1 | SQL batching (`EvaluateFarmDecisions` `ANY($1::int[])`), FAO-56 Penman–Monteith ET₀, Rice paddy water balance & sensor quarantine | **Tested** | `services/agronomy.go`, `services/decision.go`, `agronomy_phase4_test.go` |
| P4-2 | `soil_analyses` & `crop_cycles` migration (RLS), NPK-to-Urea/DAP/MOP calculator (`requires_expert_validation=true`), crop recommender & field planner UI | **Tested** | `005_phase4_agronomy_soil_crops.sql`, `services/agronomy_planner.go`, `api/agronomy_planner.go`, `routes/fields/[id]/+page.svelte` |
| P4-3 | Honest multi-crop ML evaluation (chronological + Leave-One-Sector-Out) & negative-skill artifact demotion (`baseline_only`) | **Tested** | `evaluate_honest_multicrop.py`, `services/prediction.go`, `docs/ai/ml_phase4_benchmark.json` |

### Phase 5–7 — Remaining Roadmap (with Integrated Milestones 1 & 2)
| ID | Task | Status | Target Files / Modules |
| :--- | :--- | :--- | :--- |
| P5 | Photo storage/signed URLs, vision QA + diagnosis, Tamil (`ta`) voice & UI parity | **Tested** | `006_phase5_vision_diagnoses.sql`, `services/vision/analyze.py`, `services/vision.go`, `api/vision.go`, `voice/hub.go`, `ai/{orchestrator,providers}.go`, `CropPhotoDiagnosisCard.svelte`; Python/Go unit tests, Vite build, live E2E & Chromium (`320px`/`1440px`) clean |
| P5B-M1 | Milestone 1: MQTT+REST+CSV sensor ingestion, calibration/raw separation, OWM/Tomorrow.io forecast snapshots, TimescaleDB audit & `MILESTONE_1_SENSOR_WEATHER.md` | **Tested** | `007_milestone1_sensors_weather_snapshots.sql`, `sensor_ingestion.go`, `mqtt_worker.go`, `tomorrowio.go`, `weather.go`, `milestone1_test.go`, `docs/ai/MILESTONE_1_SENSOR_WEATHER.md`; Go tests + 10/10 live E2E + `test_stack.py` clean |
| P6A-M2 | Milestone 2: Unified 4-input dataset, reusable features, RF/XGB/LGBM/LSTM/GRU benchmark, Schedule Optimizer, FastAPI `/api/v1/irrigation/*`, MLflow registry & Milestone 2 docs | **Tested** | `services/ml-irrigation/`, `infosys/api/internal/api/ml_predict.go`, 7 Milestone 2 docs in `docs/ai/`; `13,815` samples trained (`GradientBoosting` promoted, `0.331 mm` MAE) + serving & optimizer tests passed |
| P6B | Service Worker + IndexedDB offline queue, security startup guards, `500+` agri eval + 25 scenario tests | **Tested** | `sw.js`, `offlineQueue.ts`, `config_test.go`, `/metrics`, `Dockerfiles` + `ci.yml`, `eval_500_test.go` (`500/500`), `scenarios_25.py` |
| P7 | Consented feedback loop, outcome tracking & drift monitoring | **Tested** | `008_phase7_continuous_ops.sql`, `services/continuous_ops.go`, `api/continuous_ops.go`, `continuous_ops_test.go`, `settings/diagnostics/+page.svelte`, `docs/ai/CONTINUOUS_OPS.md`; Go tests, live ops E2E, Chromium (`320px`/`1440px`), `scenarios_25.py` & `test_stack.py` clean |
