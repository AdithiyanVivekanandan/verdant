# Full Regression Test Report

**Executed:** `2026-12-07`

| Suite | Command | Exit Code | Result |
|---|---|---|---|
| Backend Unit + M3 (SQLite) | `docker compose exec -T api python3 -m pytest -v tests/test_api_1to1.py tests/test_m3_notifications.py` | `0` | **6 passed, 0 failed** (`6.59s`) |
| M3 PostgreSQL 16 Integration | `docker compose exec -T -e TEST_POSTGRES_URL="postgresql+psycopg2://verdant:verdant@timescaledb:5432/verdant_ts" api python3 -m pytest -v tests/test_m3_notifications.py` | `0` | **5 passed, 0 failed** (`6.10s`) |
| ML Irrigation Evaluation & Serving | `python3 -m pytest -v services/ml-irrigation/test_ml_irrigation.py` | `0` | **3 passed, 0 failed** (`3.00s`) |
| Frontend Typecheck | `cd infosys/frontend && npx tsc --noEmit` | `0` | **Passed** |
| Frontend Production Build | `cd infosys/frontend && npm run build` | `0` | **Passed** (`24/24` routes) |
| Frontend Lint (`next lint`) | `cd infosys/frontend && npm run lint` | N/A | **Interactive prompt** (no `.eslintrc.json` committed) |
| M1 Device Auth, Quarantine & Timescale Failover | Live Python verification against `api` + `timescaledb` | `0` | **Passed** (`policy_compression`, `policy_retention`, `timescale_outbox` recovery, `0` duplicates) |
| M2 Optimiser + Weather + Security + Scenario C | Live Python verification against `api` + `ml-irrigation` | `0` | **Passed** (`15,000 L` budget cap verified, `mlflow` 6 runs persisted) |
