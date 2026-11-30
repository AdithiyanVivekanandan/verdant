# Verdant AI — Target System Design (Phases 1–7)

This specification defines the target architecture for transforming Verdant into an end-to-end agricultural intelligence and farm-management platform while preserving existing working Go Fiber, SvelteKit, Supabase PostgreSQL, and WASM UI infrastructure.

---

## 1. High-Level System Architecture

Verdant follows a **three-plane modular architecture** with strict server-side authorization and scientific grounding:

```text
+-----------------------------------------------------------------------+
|                    1. CLIENT PLANE (infosys/web)                      |
|  SvelteKit PWA + Service Worker + IndexedDB Sync Queue                |
|  Multi-thread Chat UI (Text / Voice / Photos) + Structured Cards      |
|  Apache ECharts (Measured vs Predicted) + 2.5 KB WASM 3D Terrain      |
+-----------------------------------+-----------------------------------+
                                    | HTTPS / WSS (Bearer JWT + Req-ID)
                                    v
+-----------------------------------------------------------------------+
|                2. CORE APPLICATION PLANE (infosys/api - Go)           |
|  Auth (Supabase JWKS) + Fixed Rate Limiter + Audit Middleware         |
|  Request Router & Policy Engine (Intent, Language, Cost/Model Tier)   |
|  Farm Context & Memory Manager (Fields, Crops, Preferences, Timeline) |
|  Tool Registry & Approval Engine (Read vs Confirm vs Hardware Gate)   |
|  Deterministic Engines: FAO-56 Penman-Monteith, Rice Water Balance,   |
|    SCS Effective Rain, Nutrient Balance, Fertilizer Product Converter |
|  Weather Service (OpenWeatherMap + Open-Meteo + Extremes Interpreter) |
+-------------------+-------------------------------+-------------------+
                    | Internal gRPC/HTTP            | SQL / pgvector
                    v                               v
+-----------------------------------+   +-------------------------------+
|  3. PYTHON AI & ML PLANE (ml/ai)  |   |     DATA & STORAGE PLANE      |
|  - Hybrid RAG & Citation Service  |   |  - Supabase PostgreSQL 17     |
|  - Agri-Knowledge Ingestion ETL   |   |    (pgvector, pg_trgm, RLS)   |
|  - Vision Pipeline (CV + VLM)     |   |  - Redis Hot Cache (optional) |
|  - Forecasting (XGBoost / LGBM)   |   |  - Supabase Object Storage    |
|  - Fine-Tuned Model Inference     |   |    (Private Bucket + Signed   |
|  - Offline Eval Harness (500+ Qs) |   |     Upload/Download URLs)     |
+-----------------------------------+   +-------------------------------+
```

### Architectural Boundaries & Rules
1. **No Duplicated Business Logic**: Deterministic irrigation, soil-water balances, fertilizer unit conversions, and tenant authorization live **only** in Go (`infosys/api`). Python services (`services/agri-knowledge`, `ml/`, `ai/`) are dedicated strictly to document ingestion/embeddings, hybrid reranking, computer vision inference, model training/evaluation, and benchmark scoring.
2. **Fast Request Path**: Simple telemetry, cached weather, and in-stock field status requests execute in Go without invoking an LLM, keeping P50 farm queries under `< 300 ms` (after batching SQL joins to eliminate `N+1` ~102 ms Supabase pooler round-trips).
3. **LLM Isolation**: LLMs never receive raw SQL credentials, never query the database directly, and never execute mutating operations without backend schema verification + explicit user confirmation (`tool_confirmations`).

---

## 2. Database Architecture & Supabase Migrations

Preserve all 15 existing tables and introduce versioned SQL migrations (`infosys/api/internal/database/migrations/002_*.sql` onward):

1. **Enable Extensions**:
   - `CREATE EXTENSION IF NOT EXISTS vector;` (`pgvector` for 768/1024-dim dense embeddings)
   - `CREATE EXTENSION IF NOT EXISTS pg_trgm;` (fuzzy multilingual crop/field/disease lookup)
2. **RLS Parity Across All Tables**:
   - Enforce Supabase `auth.uid()` RLS policies (`EXISTS (SELECT 1 FROM profiles p WHERE p.id = user_id AND p.supabase_user_id = auth.uid())`) on the **12 currently un-policied tables** plus all newly added tables.
3. **Conversation System (`002_conversations.sql`)**:
   - `conversations (id UUID PK, user_id UUID FK, primary_field_id INT NULL, title TEXT, language VARCHAR(8), pinned BOOLEAN, archived BOOLEAN, last_message_at TIMESTAMPTZ, created_at, updated_at)`
   - `messages (id UUID PK, conversation_id UUID FK, user_id UUID FK, client_idempotency_key VARCHAR(96), parent_message_id UUID NULL, role TEXT, content TEXT, structured_payload JSONB, intent TEXT, provider_used TEXT, model_name TEXT, citations JSONB, tool_traces JSONB, is_regenerated BOOLEAN, active BOOLEAN, created_at)`
   - `message_attachments (id UUID PK, message_id UUID FK, user_id UUID FK, storage_bucket TEXT, storage_path TEXT, mime_type TEXT, width INT, height INT, sha256 TEXT, quality_report JSONB, created_at)`
   - `conversation_context (conversation_id UUID PK FK, active_field_ids INT[], active_intent TEXT, state_json JSONB, updated_at)`
   - `conversation_summaries (id UUID PK, conversation_id UUID FK, up_to_message_id UUID, summary_text TEXT, token_count INT, created_at)`
   - `conversation_events (id BIGSERIAL PK, conversation_id UUID FK, event_type TEXT, payload JSONB, created_at)`
4. **Persistent Farmer Memory (`003_farmer_memory.sql`)**:
   - Extend `profiles`: `location_label`, `water_source`, `daily_water_budget_litres`, `farming_practice` (`conventional|organic|integrated`), `budget_tier`.
   - `farmer_memory_facts (id UUID PK, user_id UUID FK, field_id INT NULL, fact_key TEXT, fact_value JSONB, provenance TEXT CHECK (provenance IN ('user_entered','sensor_verified','soil_lab','confirmed_ai')), confidence DOUBLE PRECISION, verified_at TIMESTAMPTZ, superseded_by UUID NULL)` — *explicitly rejects unconfirmed AI guesses*.
5. **Agricultural Domain Depth (`004_agronomy_domains.sql`)**:
   - `field_geometries (field_id INT PK FK, geojson JSONB, elevation_m DOUBLE PRECISION, slope_deg DOUBLE PRECISION)`
   - `crop_cycles (id UUID PK, field_id INT FK, user_id UUID FK, crop_name TEXT, variety TEXT, sowing_date DATE, expected_harvest_date DATE, current_stage TEXT, target_yield_t_ha DOUBLE PRECISION, status TEXT)`
   - `soil_analyses (id UUID PK, field_id INT FK, user_id UUID FK, sampled_at TIMESTAMPTZ, ph DOUBLE PRECISION, ec_ds_m DOUBLE PRECISION, organic_carbon_pct DOUBLE PRECISION, n_kg_ha DOUBLE PRECISION, p_kg_ha DOUBLE PRECISION, k_kg_ha DOUBLE PRECISION, lab_source TEXT)`
   - `farm_tasks (id UUID PK, user_id UUID FK, field_id INT NULL, source_message_id UUID NULL, title TEXT, task_type TEXT, due_at TIMESTAMPTZ, status TEXT, metadata JSONB, completed_at TIMESTAMPTZ)`
   - `diagnoses (id UUID PK, user_id UUID FK, field_id INT NULL, message_id UUID NULL, attachment_id UUID NULL, detected_crop TEXT, primary_issue TEXT, alternatives JSONB, confidence DOUBLE PRECISION, severity TEXT, insufficient_evidence BOOLEAN, created_at)`
6. **Agricultural Knowledge & Hybrid RAG (`005_agri_knowledge.sql`)**:
   - `knowledge_sources (id UUID PK, source_org TEXT, title TEXT, license_status TEXT, region TEXT, url TEXT, published_at DATE, verified_at TIMESTAMPTZ, active BOOLEAN)`
   - `knowledge_records (id UUID PK, source_id UUID FK, domain TEXT, crop TEXT, variety TEXT, region TEXT, soil_type TEXT, growth_stage TEXT, record_json JSONB, content_tsv TSVECTOR, version INT, last_verified_at TIMESTAMPTZ)`
   - `knowledge_chunks (id UUID PK, record_id UUID FK, chunk_index INT, chunk_text TEXT, metadata JSONB, embedding VECTOR(768), content_tsv TSVECTOR)` with `HNSW`/`IVFFlat` vector index and `GIN(content_tsv)`.
7. **Tool Confirmation & Security Audit (`006_security_audit.sql`)**:
   - `tool_confirmations (id UUID PK, user_id UUID FK, conversation_id UUID NULL, tool_name TEXT, args_json JSONB, preview_summary TEXT, idempotency_key VARCHAR(96), status TEXT, expires_at TIMESTAMPTZ, decided_at TIMESTAMPTZ)`
   - `ai_audit_logs (id BIGSERIAL PK, user_id UUID, request_id TEXT, intent TEXT, action_type TEXT, target_resource TEXT, status TEXT, latency_ms INT, created_at TIMESTAMPTZ)`

---

## 3. Intelligence Subsystems Design

### 3.1 Request Router & Policy Engine
Classifies `(text, language, has_image, conversation_context)` in `< 20 ms` using fast lexical + lightweight classifier scoring:
- **Routes**:
  - `telemetry_fast_path`: Direct Go SQL/cache answer (no LLM cost, `< 200 ms`).
  - `irrigation_science`: Runs FAO-56 Penman–Monteith or Rice Paddy balance + weather + quality gates, then summarizes via compact LLM prompt.
  - `rag_agronomy`: Hybrid retrieval (pgvector cosine + BM25 `ts_rank_cd` + RRF reranking filtered by `region`/`crop`/`growth_stage`) -> strict citation-grounded generation (`verified | general | inferred | unknown`).
  - `vision_diagnosis`: Validates file -> blur/exposure check -> Python vision pipeline -> RAG pathology lookup -> structured diagnosis + uncertainty.
  - `agent_action`: Generates schema-validated preview card stored in `tool_confirmations`; mutation occurs **only** after signed user confirmation POST.

### 3.2 Irrigation & Soil-Water Modeling Engine
- **ET₀ Upgrade**: Implement **FAO-56 Penman–Monteith** in Go when `temperature`, `humidity`, `wind_speed`, and solar radiation (estimated via latitude/DOY/cloud cover or NASA POWER) are available; automatically record fallback flag when dropping back to Hargreaves–Samani (`missing wind/humidity`).
- **Rice vs. Upland Split**:
  - Upland crops use root-zone depletion, MAD%, infiltration, and application efficiency (`drip`, `sprinkler`, `furrow`).
  - Paddy crops (`rice`) switch to a dedicated standing-water & saturated percolation balance (`target_ponding_mm`, `daily_percolation_mm`, `bund_overflow_cap_mm`).
- **ML Retraining & Honest Gate**: Retrain in `ml/irrigation/` across all multi-crop sectors using leak-free **Leave-One-Field-Out** and **chronological** splits; prohibit promoting any ML model (`RandomForest`, `XGBoost`, `LightGBM`, `GRU`) unless **both test MAE and worst-group MAE strictly beat Persistence baseline**. Until a multi-field model passes, UI reports `baseline` / `FAO-56`.

### 3.3 Agricultural Knowledge & Ingestion (`services/agri-knowledge/`)
- ETL stages: `discover` -> `license_check` (allowlist only: FAO, ICAR/SAU open bulletins, TNAU Agritech Portal with attribution/non-commercial verification, IMD/NASA POWER/ISRIC SoilGrids open APIs) -> `parse/OCR/table_extract` -> `structured_json_schema` -> `deduplicate` -> `chunk` -> `embed` -> `upsert_pgvector`.

### 3.4 Crop Selection, Lifecycle, Soil & Fertilizer Engines
- **Crop Recommender**: Constraint filter (`season/month`, `region`, `soil_type`, `pH/EC bounds`, `water_availability`, `rotation_family` e.g., avoiding Solanaceae-after-Solanaceae wilt build-up, paddy-to-pulse nitrogen fixation) -> transparent weighted ranking outputting Pros, Risks, Water demand, Sowing window, and Yield ranges (with source citations).
- **Fertilizer Calculator**: Converts `soil_analyses` (N, P₂O₅, K₂O) vs target crop recommendation into split-stage basal/top-dress schedules, converting pure elemental nutrient requirements (`kg N / P / K`) into exact commercial bag/product quantities (`Urea 46% N`, `DAP 18-46-0`, `MOP 60% K₂O`, etc.) while keeping formulas auditable.

### 3.5 Multimodal Vision & Multilingual Voice (`en`, `hi`, `kn`, `ta`)
- **Vision**: Private Supabase Storage signed upload -> Go/Python quality gate (Laplacian variance blur check, luminance check, aspect/file magic check) -> staged CV classification (`MobileNetV3`/`EfficientNet`/`YOLO`) + VLM visual reasoning -> explicit `"Insufficient evidence / Retake photo"` threshold whenever top confidence `< 0.55` or lighting/focus fails. Never invent unregistered chemical doses.
- **Voice**: Add Tamil (`ta`) tokenization, script detection (`U+0B80–U+0BFF`), Sarvam AI / local fallback routing, short outdoor-friendly TTS phrasing, and mandatory explicit tap/voice confirmation for any state-changing task.

### 3.6 Offline PWA, Caching & Performance Optimization
- **Batch Dashboard Queries**: Collapse `/api/v1/decision/farm` per-field SQL queries (`N+1`, currently `~990 ms`) into single-roundtrip CTE / `ANY($1::int[])` PostgreSQL queries (`target < 250 ms`).
- **Offline Sync**: Add Service Worker (`static/sw.js` or VitePWA) for offline app-shell caching and IndexedDB store (`verdant-idb`) queuing soil readings, watering logs, and pending chat drafts until connectivity recovers cleanly.
- **Structured Chat Cards**: Versioned JSON schema (`v1`) validated server-side before rendering `field_status`, `weather_forecast`, `rainfall_chart`, `irrigation_plan`, `crop_recommendation`, `disease_diagnosis`, `fertilizer_calculation`, `task_confirmation`, and `clarification_request` cards via reusable Svelte + ECharts components.
