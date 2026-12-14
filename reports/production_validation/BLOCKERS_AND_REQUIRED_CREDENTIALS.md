# Blockers & Required Credentials

## 1. Web Push (Android Chrome / Browser Push)
- **Status**: `BLOCKED` (live external delivery)
- **Missing**: `VAPID_PUBLIC_KEY`, `VAPID_PRIVATE_KEY`, `VAPID_SUBJECT`, and HTTPS origin (`APP_BASE_URL=https://...`).
- **How to Complete**:
  1. Generate keys: `npx web-push generate-vapid-keys`
  2. Set `VAPID_PUBLIC_KEY`, `VAPID_PRIVATE_KEY`, `VAPID_SUBJECT` in `.env` and restart `api`.
  3. Open `https://<domain>/settings` on Android Chrome, tap **Enable Push on This Device**, and trigger `POST /api/v1/fields/{id}/alerts/evaluate`.

## 2. Twilio SMS (India)
- **Status**: `BLOCKED` (live external delivery)
- **Missing**: `TWILIO_ACCOUNT_SID`, `TWILIO_AUTH_TOKEN`, `TWILIO_FROM_NUMBER` or `TWILIO_MESSAGING_SERVICE_SID`, `TWILIO_STATUS_CALLBACK_URL`, `TWILIO_DLT_ENTITY_ID`, `TWILIO_DLT_TEMPLATE_ID`.
- **How to Complete**: Configure credentials and approved DLT templates in `.env`, consent on `/settings`, trigger a `critical` alert, and verify `delivered` callback on `/api/v1/webhooks/twilio/status`.

## 3. SendGrid Transactional Email
- **Status**: `BLOCKED` (live external delivery)
- **Missing**: `SENDGRID_API_KEY`, verified `SENDGRID_FROM_EMAIL`, `SENDGRID_EVENT_WEBHOOK_SECRET`.
- **How to Complete**: Configure SendGrid API key, verified sender, and Event Webhook (`https://<domain>/api/v1/webhooks/sendgrid/events`) in `.env`, assign a supervisor in `supervisor_assignments`, and trigger a `warning`/`critical` alert.

## 4. Tomorrow.io Secondary Weather
- **Status**: `BLOCKED` (live external fallback)
- **Missing**: `TOMORROWIO_API_KEY` in `.env`.

## 5. Non-Interactive Frontend Lint
- **Status**: `PARTIAL`
- **Action**: Commit `infosys/frontend/.eslintrc.json` (`{"extends": "next/core-web-vitals"}`) for CI `npm run lint`.
