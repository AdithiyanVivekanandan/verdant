# Deploy Verdant

## Backend on Railway or Render

Deploy the repository root as a Docker web service using `Dockerfile.api`. The container binds to the platform's `PORT` and exposes readiness at `/api/v1/health/ready`. Configure these on the backend service:

| Settings | Value |
| --- | --- |
| `APP_ENV`, `ENABLE_DEMO_LOGIN` | `production`, `false` |
| `DATABASE_URL`, `SUPABASE_URL`, `SUPABASE_ANON_KEY` | Supabase connection and authentication configuration. Set the project's `SUPABASE_JWT_SECRET` if using legacy symmetric JWTs. |
| `TIMESCALE_URL` | The database connection for telemetry history. Point it to the provisioned TimescaleDB service. |
| `APP_BASE_URL`, `CORS_ORIGINS` | The public HTTPS Vercel frontend origin |
| `GEMINI_API_KEY`, `GEMINI_CHAT_MODEL` | An AI Studio key from a free-tier project and `gemini-3.1-flash-lite` |
| `OPENROUTER_API_KEY` | The chatbot fallback uses `openrouter/free` |
| `SARVAM_API_KEY` | For Sarvam speech and the independent SDK smoke test |
| `NOTIFICATION_WORKER_ENABLED`, `NOTIFICATION_CHANNELS` | `true`, `email,telegram` |
| `RESEND_API_KEY`, `RESEND_FROM_EMAIL`, `RESEND_WEBHOOK_SECRET` | Resend API key, verified sender, and optional delivery webhook secret |
| `TELEGRAM_BOT_TOKEN`, `TELEGRAM_BOT_USERNAME` | The bot's credentials |
| `TELEGRAM_WEBHOOK_URL`, `TELEGRAM_WEBHOOK_SECRET` | The backend's public HTTPS URL ending in `/api/v1/webhooks/telegram` and a random secret |
| `TELEGRAM_POLLING_ENABLED` | `false` |
| `ML_SERVICE_URL`, `ML_SERVICE_TOKEN` | Deploy `Dockerfile.ml` as a separate cloud service for model-backed scheduling. Use its internal URL and configure the same private service token on both services. |

Keep the backend running for scheduled daily reports. If the platform suspends the service, scheduled jobs wait until it resumes. After the API is healthy, run `python -m app.messaging_cli telegram-webhook` once with the backend environment. Stop any development poller that uses the same bot before registering the webhook.

See [Railway Docker builds](https://docs.railway.com/builds/dockerfiles) and [Render web services](https://render.com/docs/web-services).

## Notification delivery

The sample configuration enables email and Telegram channels. For the brief's delivery checks, enable `email,push,sms` in `NOTIFICATION_CHANNELS`, start the notification worker and use a dedicated test account.

| Hosted check | Required configuration and evidence |
| --- | --- |
| Android Chrome Web Push | Set `VAPID_PUBLIC_KEY`, `VAPID_PRIVATE_KEY` and `VAPID_SUBJECT`. Subscribe from the HTTPS PWA and confirm receipt on the Android device. |
| Twilio SMS | Configure the account SID, API key SID and secret, and an eligible sender or Messaging Service. Set the signed HTTPS callback and approve a test handset. Verify region-specific sender and template requirements before sending. Confirm handset receipt. |
| SendGrid email | Set `EMAIL_PRIMARY_PROVIDER=sendgrid`, provide `SENDGRID_API_KEY` and `SENDGRID_FROM_EMAIL`, and configure the SendGrid event webhook verification key. Confirm receipt in an authorized inbox. Resend remains available as an alternative email provider. |
| Weather and speech | Supply `OPENWEATHERMAP_API_KEY`, `TOMORROWIO_API_KEY` and `SARVAM_API_KEY`. Verify primary weather, secondary fallback, and Hindi and Kannada translation and playback for example advisories. |

Enable email alerts or Telegram reports in Verdant Settings. The worker uses the account’s saved preferences, recipients, schedules and quiet hours. Supervisors can enable scheduled email summaries for their assigned fields. Farmers with linked Telegram can enable daily and weekly Telegram reports.

Under **Settings → Test notifications**, use **Send test email** or **Send Telegram test** to submit a one-off sample immediately. Tests go to your own account email address or your own linked Telegram chat. Each channel has a five-minute cooldown. Provider acceptance confirms submission. Check the inbox or chat to verify receipt.

## Frontend on Vercel

Use `infosys/frontend` as the Vercel project root. Set the server-only variable `VERDANT_API_URL` to the public Railway or Render origin. The Next.js API route proxies requests with the signed-in user's authorization. The browser does not need provider keys. Telegram sends its webhooks directly to FastAPI.

See [Vercel monorepo setup](https://vercel.com/docs/monorepos).

## Sarvam smoke test

From the repository root, activate the backend Python environment, install `sarvamai`, and run `python scripts/test_sarvam_chat.py`. The script reads `SARVAM_API_KEY` from the process environment or the ignored root `.env`. It submits one request to `sarvam-105b` and prints the reply. See [Sarvam's SDK quickstart](https://docs.sarvam.ai/api/getting-started/quickstart).
