# Verdant Milestone 3 setup

## Local Docker

Use a development Supabase project or an isolated PostgreSQL database. Docker Compose starts a separate TimescaleDB instance for telemetry and uses `DATABASE_URL` for the primary PostgreSQL connection. The API applies its normal schema migrations during startup. Keep the two named volumes for telemetry and ML prediction history.
The API image downloads CPU PyTorch and its vision dependencies. The ML image pins scikit-learn to the version used by the bundled model artifacts.

1. Set local values in a private root `.env` using `.env.example` as the reference. Set `DATABASE_URL`, `SUPABASE_URL`, and `SUPABASE_ANON_KEY` for the development account environment. Use the project’s local JWT verification configuration if enabled, or allow the backend to validate against Supabase. Set a strong `ML_SERVICE_TOKEN` shared by the API and ML service.
2. Leave `NOTIFICATION_WORKER_ENABLED=false` for development smoke tests. Set it to `true` only in the environment where Verdant should deliver queued notifications.
3. Run `docker compose --env-file .env config --quiet`, then `docker compose --env-file .env up -d --build --wait`.
4. Open [the local app](http://127.0.0.1:3000). The browser calls the same-origin Next.js proxy. The proxy connects to `http://api:8004`, and FastAPI connects to `http://ml-irrigation:8005`. The local backend, ML, and database ports bind to loopback.

Use HTTPS or localhost for the service worker, browser push and microphone. With providers disabled, check navigation, the manifest, the offline page, field ownership, and PDF/CSV exports before enabling delivery.

## Provider settings

Store these settings in the API's server-side environment. In local Docker this is the private root `.env`. In hosted deployments it is the environment-specific `~/verdant-staging/.env` or `~/verdant-production/.env` on the host. Keep provider settings out of browser builds, GitHub logs, and committed files.

| Provider | Required settings | Setup and verification |
| --- | --- | --- |
| Sarvam | `SARVAM_API_KEY` | Create a key in the Sarvam dashboard. Keep `SARVAM_CHAT_MODEL` set to the supported chat model for the account. Test a short voice question and a recorded alert and schedule in Hindi and Kannada on the authorized test account. |
| Browser push | `VAPID_PUBLIC_KEY`, `VAPID_PRIVATE_KEY`, `VAPID_SUBJECT` | On a trusted machine, run `umask 077` and `npx web-push generate-vapid-keys --json > /path/to/private/verdant-vapid.json`. Enter the generated pair in the server secret store, set `VAPID_SUBJECT` to a monitored `mailto:` address, and register an authorized test browser from Settings. Keep the pair stable across releases. Existing browsers must re-enrol if the key rotates. |
| Twilio | `TWILIO_ACCOUNT_SID`, `TWILIO_AUTH_TOKEN`, either `TWILIO_MESSAGING_SERVICE_SID` or `TWILIO_FROM_NUMBER`, and `TWILIO_STATUS_CALLBACK_URL` | Verify the sender, destination, and any applicable country registration in the Twilio account. Set the exact externally visible HTTPS callback to `/api/v1/webhooks/twilio/status`. Use a consenting test number and explicit authorization before a live send. Consult the provider console before retrying jobs in `reconcile`. |
| Resend | `RESEND_API_KEY`, `RESEND_FROM_EMAIL`, `RESEND_WEBHOOK_SECRET` | Keep `EMAIL_PRIMARY_PROVIDER=resend`. Verify the sending domain in Resend and set the signed webhook to `/api/v1/webhooks/resend/events`. Set `APP_BASE_URL` to the public HTTPS frontend origin so rendered messages can include valid CTA links. |

The email template is a Jinja source file. Preview the rendered HTML returned by `build_alert_email_bodies` for a fixture payload. Daily reports count recorded schedules and alert events for assigned fields and include valid moisture readings from the report day. Weekly reports cover seven completed local reporting days and report missing measurements separately.

## Staging and production

Set up a pre-existing Docker host with Compose, a TLS reverse proxy, and read access to the three GHCR images. Configure a separate GitHub environment per target, preferably with a production reviewer.

- Set environment secrets `DEPLOY_SSH_HOST`, `DEPLOY_SSH_USER`, `DEPLOY_SSH_KEY`, and `DEPLOY_SSH_KNOWN_HOSTS`. Pin the verified host key and preconfigure private GHCR pull access on the host if needed. Set the `VERDANT_PUBLIC_URL` environment variable to the public HTTPS origin.
- Create the relevant deploy directory and its mode-0600 server-side `.env`. Set `DATABASE_URL` using the target Supabase PostgreSQL connection with TLS, the Supabase authentication settings, `CORS_ORIGINS` and `APP_BASE_URL` with the exact frontend origin, and a strong `ML_SERVICE_TOKEN`. Configure `TIMESCALE_URL` if using a separate telemetry instance.
- Point the reverse proxy to the loopback web port and pass requests to the frontend, including signed provider webhooks under `/api/v1`. Set a request-body limit appropriate for the existing report and image APIs. The short speech endpoint separately enforces a 4 MiB recording limit.
- Run the manual **Deploy Verdant** workflow for the target. It runs CI, publishes all three images, waits for Compose health checks, and checks the public manifest and API readiness endpoint. Use the release's SHA/run tag to identify what was deployed.
- Review the Next.js support policy before a public production release. The project uses Next.js 14, which is outside the current LTS window. [Next.js support policy](https://nextjs.org/support-policy)

## Scheduling dependency

`GET /api/v1/irrigation/schedule/today` still uses the existing guidance path when it creates a schedule. The Module 3 dashboard now consumes the actual schedule entries. Integration with ML-driven schedule creation remains a separate Module 2 dependency.
