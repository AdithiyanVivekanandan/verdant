# Verdant

Verdant is a mobile-first irrigation advisory PWA for smallholder and multi-crop farms. It combines soil-moisture readings, weather, crop stage and irrigation history to recommend when to water and how much to apply. Farmers can review schedules, see field alerts, record irrigation and export PDF or CSV reports. The interface supports English, Hindi and Kannada.

## Architecture

```mermaid
flowchart LR
    Device[Sensor or manual reading] --> API[FastAPI]
    UI[Next.js PWA] <--> API
    API <--> DB[(PostgreSQL)]
    API --> TS[(TimescaleDB telemetry)]
    Weather[OpenWeatherMap and Tomorrow.io] --> API
    API <--> ML[Model service and schedule optimizer]
    API --> Alerts[Alert rules and delivery queue]
    Alerts --> Providers[Web Push, SMS, email and Telegram]
    API <--> Sarvam[Sarvam translation and speech]
```

- `infosys/frontend` contains the Next.js application, service worker, app manifest, translation dictionaries and ECharts visualizations.
- `infosys/backend` contains the FastAPI API, Supabase Auth integration, PostgreSQL migrations, telemetry outbox, alert worker, report exports and Sarvam integration.
- `services/ml-irrigation` contains feature preparation, the Starlette model service, trained artifacts, benchmark results and schedule optimizer. The FastAPI application exposes the field-facing scheduling API.
- `docs` and `reports/production_validation` contain deployment, API, benchmark and verification documentation.

## Run locally

Use Docker with the Compose plugin. From the repository root, create a local configuration if one does not already exist.

```bash
test -f .env || cp .env.example .env
docker compose config --quiet
docker compose up -d --build --wait
docker compose ps
```

The sample configuration uses the Compose service name `timescaledb` for the primary database. For an app process running directly on the host, use `localhost:5433` instead. Keep provider keys and database secrets in your local environment or deployment secret store.

| Component | Local address |
| --- | --- |
| PWA | <http://localhost:3000> |
| FastAPI docs | <http://localhost:8004/docs> |
| API readiness | <http://localhost:8004/api/v1/health/ready> |
| ML health and model load | <http://localhost:8005/health> |

Set `SUPABASE_URL` and `SUPABASE_ANON_KEY` for browser sign-in with a test account. Set `OPENWEATHERMAP_API_KEY` for live weather. Weather and speech display unavailable states when their providers are unconfigured. To smoke-test the API with a disposable local database, start it with `APP_ENV=development` and `ENABLE_DEMO_LOGIN=true`, then request `/api/v1/auth/me` with the development bearer token `demo-token`. Keep demo login disabled on shared and hosted environments.

## Verify and demonstrate

- In `infosys/frontend`, run `npm ci`, `npm run lint`, `npx --no-install tsc --noEmit`, `node --test checks/*.test.cjs`, and `npm run build`.
- In `infosys/backend`, install `requirements.txt` in a Python 3.12 environment, then run `APP_ENV=development DATABASE_URL=sqlite:// NOTIFICATION_WORKER_ENABLED=false ML_SERVICE_URL=http://127.0.0.1:1 python -m pytest -q tests`. For PostgreSQL checks, use a disposable database and point `DATABASE_URL`, `TEST_DATABASE_URL`, and `TEST_POSTGRES_URL` at it.
- In a separate Python 3.12 environment, install `services/ml-irrigation/requirements.txt` and `httpx==0.28.0`. From the repository root, run `APP_ENV=development ML_SERVICE_TOKEN=test-dev-token python -m unittest discover -s services/ml-irrigation -p 'test_*.py' -v`.
- With Compose running, run `python test_stack.py` to validate the PWA assets, API proxy and model health. Set `VERDANT_TEST_TOKEN` to a test account token to include authenticated endpoints.
- For the demo, sign in with a test farmer, register a field and a sensor, record a low-moisture reading, review weather and the irrigation recommendation, inspect the alert, and export the field report. Set a daily water budget and supply supported crop, usable sensor and current weather data to exercise the optimizer. Use a dedicated test account and clearly identify example data.

The [CI workflow](.github/workflows/ci.yml) defines checks for pushes to `main` and `final-dockerized`. The [ML serving reference](docs/ai/ML_SERVING_API.md) covers prediction and scheduling endpoints. The [deployment guide](docs/cloud-deployment.md) and [deployment workflow](.github/workflows/deploy.yml) cover hosted configuration. Production Compose uses external PostgreSQL and requires `TIMESCALE_URL` for Timescale telemetry. The SSH workflow needs a deployment host and a public HTTPS origin. Run its staging job from the submission branch or its production job from `main`.

## Model results and project scope

The recorded benchmark used 13,815 aligned samples across five zones from the 2025 Arnesano field trial. On the chronological holdout, Gradient Boosting reached **0.331 mm MAE** and **0.9068 R²** against estimated irrigation-demand targets. The moisture forecast retained persistence at **3.067 percentage points MAE**. The system converts predicted demand into litres, runtime and a suggested window, subject to rainfall, data quality and farm water-budget constraints. Water savings and crop-yield effects require field trials.

The PWA uses a project service worker, project translation dictionaries and ECharts. The implementation covers the requested PWA, UI localization and chart workflows. The brief names `next-pwa`, `next-i18next` and Chart.js or Recharts. Model evaluation and dataset details are in the [benchmark](services/ml-irrigation/benchmark_report.json) and [data provenance](infosys/docs/DATA_PROVENANCE.md).

## Submission verification

The 28 December local run passed 109 backend and vision tests against disposable PostgreSQL and three model-service tests. The two live email cases were skipped. The Next.js production build, type checking, lint, service worker and localization checks passed.

An isolated four-service run passed a synthetic sensor-to-schedule-to-alert scenario, including the TimescaleDB mirror and both export formats. The optimizer capped the fixture at 12,000 L. On the same machine and fixture, the API proxy returned all 100 responses with five concurrent clients and all 200 with 20 clients. The 95th-percentile times were 92 ms and 175 ms respectively. These timings describe a short local test of four API routes.

Chromium rendered the authenticated dashboard, reports and alerts at 390 px and 768 px. Firefox rendered those pages at 1,024 px. The Chromium dashboard loaded in about 24 seconds with a simulated 400 kbps download and 400 ms latency. This leaves cold-load performance on slow mobile connections as a pilot concern.

The 28 December verification obtained live OpenWeatherMap observations and forecasts and valid Sarvam audio for one synthetic advisory in Hindi and Kannada. Tomorrow.io fallback still needs a provider key. Broader language review and hosted playback remain open.

Live deployment sign-off requires an HTTPS URL and test account, Android Chrome Push with VAPID, Twilio delivery to an opted-in test handset, and SendGrid delivery from a verified sender to an authorized inbox. Resend is the default configured email route in the sample environment. Historical local results and limitations are recorded in the [regression report](docs/quality/FULL_REGRESSION_TEST_REPORT.md).
