# Verdant — Smart Irrigation & Agronomic Intelligence Platform

Verdant is a comprehensive, production-grade precision irrigation and agronomic intelligence platform designed for smallholder and multi-crop farmers. It combines real-time soil moisture telemetry, FAO-56 root zone depletion arithmetic, weather forecasts, embedded machine learning forecasting models, and a multilingual AI copilot powered by Ollama and Sarvam AI.

---

## 🏛️ System Architecture

```
┌────────────────────────────────────────────────────────────────────────┐
│                   SvelteKit Frontend (Port 5173)                       │
│    • Real-time Farm Dashboard & Telemetry Visualizations               │
│    • Water Usage Analytics, ECharts Trends, Planned vs. Actual         │
│    • Multilingual Sarvam AI Copilot (English, Hindi, Kannada)         │
│    • Speech-to-Text Voice Input & Executable Action Cards              │
└───────────────────────────────────┬────────────────────────────────────┘
                                    │ HTTP / Vite Proxy (/api/v1)
                                    ▼
┌────────────────────────────────────────────────────────────────────────┐
│                      Go Fiber Backend (Port 8004)                      │
│    • High-Performance REST API with Jackc/pgx Connection Pool         │
│    • Native Copilot Router (/api/v1/copilot/chat)                      │
│    • Dashboard Telemetry Aggregator (/api/v1/dashboard/*)              │
│    • Direct ML Predictor & Status (/api/v1/ml/*)                       │
│    • FAO-56 Dual Crop Coefficient Water Balance Engine                 │
└──────────────┬────────────────────┬────────────────────┬───────────────┘
               │                    │                    │
               ▼                    ▼                    ▼
┌──────────────────────┐ ┌──────────────────────┐ ┌──────────────────────┐
│  Supabase PostgreSQL │ │   Ollama & Sarvam AI │ │ Embedded RandomForest│
│  • Remote DB Pool    │ │  • mashriram/sarvam-1│ │  • 24h Horizon Model │
│  • Profiles, Fields  │ │  • llama3.2 (Local)  │ │  • Pure Go Inference │
│  • Sensors, Readings │ │  • Sarvam Cloud API  │ │  • Zero Python Deps  │
│  • Events, Schedules │ │  • Multilingual Chat │ │  • FAO-56 Refill Bal │
└──────────────────────┘ └──────────────────────┘ └──────────────────────┘
```

---

## 🚀 Key Modules & Capabilities

### 1. Go Backend (`infosys/api`)
- **Engine**: Fiber v2 + `jackc/pgx/v5` connection pooling.
- **Port**: `8004` (configurable via `.env`).
- **Endpoints**:
  - `GET /health`: Health status.
  - `GET /api/v1/auth/me`: Authenticated user profile (Supabase JWT / dev mode).
  - `GET /api/v1/dashboard/summary`: Summary metrics (total fields, average moisture, healthy fields, attention alerts).
  - `GET /api/v1/dashboard/fields`: Live telemetry summaries per field (crop band, status, threshold low/high).
  - `GET /api/v1/dashboard/alerts`: Active farm warnings and sensor delay alerts.
  - `GET /api/v1/fields/`: Full field CRUD.
  - `GET /api/v1/sensors/`: Telemetry probe readings.
  - `GET /api/v1/irrigation/schedule/today`: Daily scheduled valve operations.
  - `GET /api/v1/analytics/water-usage`: Historical and aggregated consumption analytics.
  - `GET /api/v1/ml/models/status`: Active model metadata, metrics, and provenance.
  - `POST /api/v1/ml/predict`: Direct simulation and 24h moisture inference with FAO-56 balance.
  - `POST /api/v1/copilot/chat`: Multilingual LLM copilot with automated action generation.

### 2. SvelteKit Frontend (`infosys/web`)
- **Stack**: SvelteKit 2, Svelte 5 runes (`$state`, `$derived`), Tailwind CSS, Lucide icons, Apache ECharts.
- **Port**: `5173` (proxies `/api/v1` to Go backend at `http://127.0.0.1:8004`).
- **Features**:
  - **Overview Dashboard**: Live field insight hero, 6 responsive KPI tiles, today's schedule, moisture area charts, and attention alerts.
  - **Field Management**: Detailed telemetry per plot, threshold targets, soil and crop parameters.
  - **Water Usage Reports**: Daily/weekly/monthly consumption trends, crop breakdown, and CSV data export.
  - **Interactive Guidance**: FAO-56 calculated irrigation volume, duration, and explainable advice.
  - **Sarvam AI Agronomist Copilot**: Floating assistant supporting English, Hindi, and Kannada voice and text inputs with interactive execution cards (`ACCEPT_SCHEDULE`, `LOG_IRRIGATION`, `RECORD_READING`, `ML_PREDICTION`).

### 3. Database (`Supabase PostgreSQL`)
- **Connection**: `db.rftfsaxwxlqdayynmevw.supabase.co:5432/postgres`.
- **Tables**: `profiles`, `fields`, `sensors`, `sensor_readings`, `weather_records`, `alerts`, `irrigation_events`, `irrigation_schedules`, `irrigation_predictions`, `field_irrigation_settings`, `farmer_irrigation_preferences`.
- **Authentication**: Supabase JWT verification with automatic developer bypass for demo workflows.

### 4. AI & Multilingual LLMs (Ollama & Sarvam AI)
- **Local GPU Inference via Ollama**:
  - `mashriram/sarvam-1:latest` (2.5B, trained for Indic languages — Hindi, Kannada, Tamil, etc.).
  - `llama3.2:latest` (3.2B, deep agronomic reasoning and FAO-56 balance explanation).
- **Sarvam AI Cloud Support**: Seamless fallback to Sarvam AI API (`https://api.sarvam.ai/v1/chat/completions`) when `SARVAM_API_KEY` is present.
- **Rule Engine Fallback**: Deterministic FAO-56 synthesis engine guaranteeing answers even when offline.

### 5. Machine Learning Models
- **Soil Moisture 24h Forecaster**:
  - Random Forest Regressor trained on the Adamo et al. Mendeley Precision-Irrigation dataset (`DOI: 10.17632/c837v6p8ph.2`).
  - Validation MAE: `1.52` (beats persistence baseline MAE `1.78`).
  - Validation RMSE: `2.01`, $R^2$: `0.89`.
  - Exported and embedded in Go (`internal/ml/artifacts/soil_moisture_horizon.json`) for pure Go execution with sub-millisecond latency and zero Python runtime dependency.
- **FAO-56 Soil Water Balance**:
  - Hargreaves-Samani reference evapotranspiration ($ET_0$).
  - Effective rainfall calculation (USDA-SCS).
  - Crop coefficient ($K_c$) root zone depletion:
    $$\Delta \theta = D_{r,i-1} - (P - RO) - I + ET_c$$

---

## ⚡ Quickstart

### Prerequisites
- **Go 1.22+**
- **Node.js 20+** & npm
- **Ollama** running locally with `mashriram/sarvam-1:latest` or `llama3.2:latest`

### Start All Services (One Command)
```bash
make dev
# OR:
./start.sh
```

### Individual Services
```bash
# Start Go backend on :8004
make backend

# Start SvelteKit frontend on :5173
make frontend

# Check status of all components
make status
```

### Verification & Testing
```bash
# Run unit tests across Go and SvelteKit
make test

# Run live API end-to-end integration tests (13 endpoints)
make test-api
```

---

## 📡 API Endpoints Reference

| Method | Endpoint | Description |
|---|---|---|
| `GET` | `/health` | Health check |
| `GET` | `/api/v1/dashboard/summary` | Dashboard KPI counters & status counts |
| `GET` | `/api/v1/dashboard/fields` | Per-field moisture summaries with thresholds |
| `GET` | `/api/v1/dashboard/alerts` | Critical deficit and telemetry alerts |
| `GET` | `/api/v1/fields/` | List all registered fields |
| `POST` | `/api/v1/fields/` | Register new field |
| `GET` | `/api/v1/sensors/` | Query sensor readings |
| `POST` | `/api/v1/sensors/` | Log new moisture probe reading |
| `GET` | `/api/v1/weather/current/:field_id` | Current live or demo weather |
| `GET` | `/api/v1/irrigation/schedule/today` | Today's irrigation schedules |
| `POST` | `/api/v1/irrigation/schedule/:id/accept` | Confirm irrigation schedule |
| `POST` | `/api/v1/irrigation/schedule/:id/skip` | Skip scheduled cycle |
| `POST` | `/api/v1/irrigation/events` | Record measured irrigation event |
| `GET` | `/api/v1/analytics/water-usage` | Aggregated consumption series & crop breakdown |
| `GET` | `/api/v1/ml/models/status` | Model training metadata & validation metrics |
| `POST` | `/api/v1/ml/predict` | Run direct Random Forest 24h prediction |
| `POST` | `/api/v1/copilot/chat` | AI Agronomist Copilot (Ollama / Sarvam AI) |

---

## 🌐 Environment Variables

In `infosys/api/.env`:
```ini
PORT=8004
APP_NAME=Verdant
APP_ENV=development
DATABASE_URL=postgresql+psycopg2://postgres:YOUR_DB_PASSWORD@db.YOUR_PROJECT_REF.supabase.co:5432/postgres
SUPABASE_URL=https://YOUR_PROJECT_REF.supabase.co
SUPABASE_ANON_KEY=YOUR_SUPABASE_ANON_KEY
SUPABASE_SERVICE_ROLE_KEY=YOUR_SUPABASE_SERVICE_ROLE_KEY
SUPABASE_JWT_SECRET=YOUR_SUPABASE_JWT_SECRET
OPENWEATHERMAP_API_KEY=YOUR_OPENWEATHERMAP_API_KEY
CORS_ORIGINS=http://localhost:3000,http://localhost:5173,http://localhost:5174,http://127.0.0.1:5173
```
