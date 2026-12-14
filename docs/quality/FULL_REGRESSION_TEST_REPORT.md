# Verdant regression and deployment verification

## Local regression suite

Ran the FastAPI suite in the built API image with `DATABASE_URL` and `TEST_DATABASE_URL` pointing to a dedicated PostgreSQL database in the local Compose Timescale instance. The application test worker was disabled. SDK mocks and generated signing keys were used for delivery cases.

```text
python -m pytest -q -p no:cacheprovider tests /app/services/vision/test_vision.py
76 passed, 2 skipped, 2 warnings in 19.64s
```

The skipped cases were real SendGrid and Resend delivery. The warnings were existing Starlette/AnyIO and Pydantic deprecations. The suite includes 44 distinct Copilot questions, two test connections for queue claiming, cryptographic callback fixtures, source-data mutations, owner isolation, and PDF and CSV response checks. The 44 questions check that the required records and missing-data states appear in the evidence. They do not establish quality of live LLM answers.

`./node_modules/.bin/tsc --noEmit --incremental false`, Python compile checks, and `git diff --check` passed. The Next.js production build completed all 24 static page generation slots. Build output reported a missing ESLint dependency. Google font fetches retried during the build.

## Deployed Compose stack

| Check | Result | Status |
| --- | --- | --- |
| `docker compose up -d --build --wait --wait-timeout 120 ml-irrigation api web` | Four services healthy, three rebuilt, Timescale container retained | VERIFIED |
| Supabase PostgreSQL | Configured hostname matched Supabase and `SELECT 1` succeeded. Migration ledger includes 008 through 011 | VERIFIED |
| Timescale | Detailed health returned `connected`. PostgreSQL hypertable catalog contained `sensor_telemetry`. Fixture measurements 19.5% and 61.0% mirrored | VERIFIED |
| FastAPI and Next.js | Health and report page served expected bodies. Protected report route returned 401 through both API and Next.js proxy | VERIFIED |
| ML artifact | `model_loaded=true`, schema `v2.0`, model name and version verified. Approved artifact produced different outcomes with varied inputs | VERIFIED |
| ML optimizer | Response returned `optimized_schedule` and respected 12,000 L fixture budget | VERIFIED |
| Vision upload | CPU image loaded the 22-class checkpoint. The isolated HTTP upload ran the model, persisted the labeled morphology result, and rejected an invalid image with 422 | VERIFIED for fixture inference and persistence |
| API cache controls | `private, no-store` observed on the deployed API proxy. Service worker revision 4 bypasses API responses | VERIFIED |
| Notification worker | Isolated running worker claimed a real database row and retained it as retrying with a provider configuration error | VERIFIED locally |
| OpenWeather | Configured provider returned HTTP 200 and actual temperature and humidity fields | VERIFIED |
| SendGrid, Resend, Sarvam | Unconfigured in the deployed API | BLOCKED |

## Browser, export, and mutation evidence

Headless Chromium ran the production Next.js image against an isolated API built from the same image as the deployment. Selecting a single report field changed measured water from 770 L to 350 L. A subsequent 55 L write and refresh showed 405 L for that field. The chat selector defaulted to the whole farm, and the weather selection queried the second field for 24 hours and displayed its 12 mm observation.

Separate checks verified PostgreSQL fields and crop-cycle persistence, both authorized fields in the farm chat response, exact field scope in an individual chat request, and 4,500 INR fixture revenue. CSV rows were parsed and verified against scope and measurements. PDF text extraction showed the fixture names, 19.5% and 61.0% measurements, the stored model version, and missing-data sections. Only the farm export included both fields.

Still open are live email and Sarvam, controller integration, historical financial records, all-member supervisor browser flows, and complete provenance for legacy untagged rows. The acceptance criteria have not all been independently verified.

## Farm Today follow-up

The populated Supabase schema uses `crop_name` for crop cycles and `issued_at` for forecast snapshots. The API now maps to those columns. Migration 012 also preserves existing data in databases initialized from the earlier Python schema. Notification polling and delivery now run off the request event loop. Proxy reads have a 20-second deadline with a retryable response when the upstream stalls.

Against an existing farm in the deployed Supabase database, verification writes were rolled back. The Daily Brief returned 200 in 0.31 seconds, down from 12.22 seconds before batching. The dashboard summary returned 200 in 0.21 seconds and today's schedule returned 200 in 0.32 seconds.

The isolated PostgreSQL and vision suite finished with **78 passed, 2 skipped**. The remaining skips require live email credentials.
