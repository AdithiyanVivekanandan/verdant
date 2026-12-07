# Security & Operational Audit Report

## Verified Controls
- **Authentication**: Unauthenticated requests to `/api/v1/alerts` return `401 Unauthorized`.
- **Cross-Farmer Isolation**: Verified Farmer A receives `404` on Farmer B's `/fields/{id}` and `/fields/{id}/alert-config`, and `403` on Farmer B's `/alerts/{id}`.
- **Supervisor Scope**: Verified non-supervisor receives `403` on `/api/v1/supervisor/notification-summary`.
- **Secret Protection**: Verified `GET /api/v1/notifications/push/subscriptions` never returns `p256dh` or `auth`; `GET /api/v1/notifications/push/vapid-public-key` returns only `public_key`; no provider credentials appear in API responses or `.env.example`.
- **Device Authentication**: Verified `POST /api/v1/sensors/device-ingest` enforces `X-Device-Key` (SHA-256 hash comparison via `hmac.compare_digest`) and `X-Device-Signature` (HMAC-SHA256), returning `401` on invalid credentials.
- **Webhook Signature Verification**: `verify_twilio_signature` (`X-Twilio-Signature`) and `verify_sendgrid_signature` (ECDSA) reject forged requests with `403` whenever secrets are configured.
- **Rate Limiting**: Sliding-window rate limiting active on `/notifications/preferences`, `/notifications/push/subscribe`, and `/fields/{id}/alert-config` (`429` on excess).

## Security & Operational Weaknesses / Limitations
1. **Development `demo-token` bypass**: Active when `APP_ENV=development`; **must** ensure `APP_ENV=production` in production deployments.
2. **Webhook secrets optional when unset**: In development, if `TWILIO_AUTH_TOKEN` or `SENDGRID_EVENT_WEBHOOK_SECRET` is empty, webhook signature enforcement is skipped; production startup should enforce non-empty webhook secrets when those providers are enabled.
3. **In-process rate limiter**: `_RATE_BUCKETS` is per-worker memory; multi-instance production deployments should move rate limiting to a reverse proxy / API gateway or shared store.
4. **HTTPS required**: Production Web Push and Twilio/SendGrid webhooks require TLS termination (`https://`) in front of `web` and `api`.
5. **Database Backups**: Automated `pg_dump` / Supabase PITR and TimescaleDB volume snapshots (`timescale_data`) must be scheduled in operations runbooks.
