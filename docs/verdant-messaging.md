# Verdant Telegram and SMS setup

Telegram and SMS use the existing FastAPI notification outbox, dispatcher and PostgreSQL database. Email and Web Push keep their existing provider configuration. Apply migration `014_messaging_channels.sql` on the API database before enabling these channels. API startup runs migrations. The migration adds two private backend tables for Telegram connections and the Twilio test budget. It does not backfill profiles, grant consent, or queue messages.

Use the same PostgreSQL database for the API, queue worker and operator commands. Docker Compose passes the variables from the root `.env` to the API service. The deployment Compose file loads the deployed API service's `.env`. Set `APP_BASE_URL` to the public HTTPS Verdant web address where users sign in, and enable `NOTIFICATION_WORKER_ENABLED` when the deployment is ready. Keep credentials in backend environment variables and separate development bots and databases from production.

## Telegram

1. Open [@BotFather](https://t.me/BotFather), run `/newbot` and follow the prompts. Configure `TELEGRAM_BOT_TOKEN` and `TELEGRAM_BOT_USERNAME` using the bot username without its leading `@`. Keep the token private. [Telegram bot setup](https://core.telegram.org/bots/features#botfather)
2. Choose one update mode per bot. For a public deployment, expose `POST /api/v1/webhooks/telegram` over HTTPS, put its complete public URL in `TELEGRAM_WEBHOOK_URL`, and set `TELEGRAM_WEBHOOK_SECRET` to a random secret using letters, digits, hyphens or underscores. Set `TELEGRAM_POLLING_ENABLED=false`. Register the endpoint after the API starts.

   ```sh
   docker compose exec api python -m app.messaging_cli telegram-webhook
   ```

   For local development, use a dedicated bot with no registered webhook. Leave `TELEGRAM_WEBHOOK_URL` empty. Set `APP_ENV=development` and `TELEGRAM_POLLING_ENABLED=true`. Run one foreground poller after the database and API are ready. It checks Telegram for an existing webhook before consuming updates.

   ```sh
   docker compose exec api python -m app.messaging_cli telegram-poll
   ```

   When reusing a bot formerly configured for webhooks, remove its webhook via Telegram's `deleteWebhook` before polling. Use the official Bot API for webhook registration, `getWebhookInfo`, and polling details. [Telegram Bot API](https://core.telegram.org/bots/api#getting-updates)
3. Sign in to Verdant as a farmer. In Settings select **Connect Telegram**, then **Open Telegram** and press **Start** in the private bot chat. Return to Verdant and confirm the connection status. Turn on Telegram messages and save notification preferences. The link expires after 10 minutes and is consumed once. **Disconnect Telegram** also revokes any outstanding link and prevents dispatch to the previous connection.
4. Verify using an existing field event in a test field, then inspect its Telegram job under the authenticated `GET /api/v1/notifications/{job_id}` endpoint. The provider message ID confirms Telegram accepted the message. Check the private bot chat to confirm receipt. Verdant schedules daily summaries from 06:00 and weekly reports on Mondays from 07:00 in the saved notification timezone. Quiet hours can delay delivery. Irrigation updates use the existing material-change rules.

## Twilio SMS

In the Twilio Console create an API key with permissions to create and read Messages. Set `TWILIO_ACCOUNT_SID`, `TWILIO_API_KEY_SID`, and `TWILIO_API_KEY_SECRET`. Set either an SMS-capable `TWILIO_FROM_NUMBER` in E.164 format or `TWILIO_MESSAGING_SERVICE_SID`. If both are set, Verdant uses the Messaging Service. [Twilio API keys](https://www.twilio.com/docs/iam/api-keys) · [Messages API](https://www.twilio.com/docs/messaging/api/message-resource)

For status callbacks, set `TWILIO_STATUS_CALLBACK_URL` to the exact public HTTPS URL ending in `/api/v1/webhooks/twilio/status`. Keep `TWILIO_AUTH_TOKEN` for webhook signature validation. The REST client authenticates with the API key. Verdant attaches a job reference to the callback URL and records signed status changes. [Twilio webhook signatures](https://www.twilio.com/docs/usage/webhooks/webhooks-security)

For India destinations, verify Twilio SMS geographic permissions, trial recipient verification, sender eligibility and the selected routing before attempting a live submission. Twilio documents separate international and domestic gateways. Its domestic route requires DLT entity and sender registration and matching templates, including applicable variable tagging and whitelisting. Configure the approved sender and template through Twilio before using domestic routing. Verdant's built-in alert and manual-test bodies are free form, so the domestic route may require adapting those bodies to the approved template. Stop on a trial, geography, registration or template error and inspect the reported provider code. [Twilio India SMS guidelines](https://www.twilio.com/en-us/guidelines/in/sms)

### Dry run and single live submission

Keep `TWILIO_SMS_TEST_MODE=true`. Set `TWILIO_SMS_ALLOWED_RECIPIENT` to one opted-in test number in E.164 format. The default limit is two reservations per Twilio account in the shared database. Set `TWILIO_SMS_TEST_MAX_SENDS=1` to limit this verification to one. The maximum accepted setting is two.

Save the same number and SMS opt-in in the test farmer's Verdant settings. Run the dry run to validate environment settings, verify that the farmer is eligible and review the masked sender and recipient plus budget usage.

```sh
docker compose exec api python -m app.messaging_cli twilio-test --farmer-id <test-farmer-uuid>
```

After confirming the sender and recipient, submit one message explicitly. The command prompts for the full recipient and sender confirmation. Queue startup, ordinary alert dispatch and automated tests do not submit test SMS.

```sh
docker compose exec api python -m app.messaging_cli twilio-test --farmer-id <test-farmer-uuid> --send
```

The budget reservation commits before the provider call and stays consumed after any error or timeout. Preserve the budget table across restarts and use the same database for any follow-up. If submission is ambiguous, check the Twilio Console before taking further action.

Use the returned Twilio Message SID to inspect status without sending another SMS. Check the signed callbacks in notification detail or query Twilio directly.

```sh
docker compose exec api python -m app.messaging_cli twilio-status <message-sid>
```

`queued` and `sent` indicate submission progress. `delivered` is Twilio's delivery report. Check the handset if receipt must be confirmed. `failed` and `undelivered` include a provider error code when Twilio supplies one. Allow a second submission only if the first test did not establish functionality, the cause is understood, and the configured budget allows it.

For a separate production rollout, setting `TWILIO_SMS_TEST_MODE=false` enables normal queue delivery to consenting farmers. SMS routes critical alerts and sensor failures according to the saved severity preference.
