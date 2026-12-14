# Verdant M3 notification implementation audit

**Audit date** 7 December 2026 (India)  
**Source** `ec9e6c4` and the working tree, including the onboarding changes from this audit  
**Overall** **PARTIAL**. PostgreSQL contains the existing M3 schema. The running API was unhealthy, the ML prediction write path is missing, and all three channels lack live credentials. Production readiness has not been demonstrated.

**Status key** — **COMPLETE** means verified within the stated scope. **PARTIAL** means some behavior is implemented or verified. **MISSING** means the capability has no implementation. **BROKEN** means source or execution evidence shows a specific failure. **BLOCKED** means a prerequisite is missing. **UNVERIFIED** means available evidence does not establish the result.

## 1. Implementation and end-to-end trace

| Stage | Status | Evidence |
| --- | --- | --- |
| ML service output to persisted prediction | **MISSING** | [Direct prediction](../../infosys/backend/app/api/v1/endpoints/irrigation_analytics_ml.py) calls the ML service and returns its result. [ML scheduling](../../infosys/backend/app/api/v1/endpoints/full_parity.py) also returns a result. The notification evaluator reads `irrigation_predictions`, and no application writer or ML-triggered evaluator was found in the reviewed Python paths. A healthy ML container does not close this handoff. |
| Threshold evaluation | **PARTIAL** | [Alert engine](../../infosys/backend/app/services/alert_engine.py) evaluates the latest persisted prediction or a test override and the latest sensor, soil, and weather readings. The forecast rule checks threshold, configured confidence and 12-hour freshness. Rules include hysteresis, cooldown, active-alert suppression, and recovery. The evaluator is wired to manual field evaluation and sensor ingest. [Sensor ingest](../../infosys/backend/app/api/v1/endpoints/fields_sensors.py) suppresses evaluation exceptions after the reading is saved. |
| Alert and transaction outbox | **COMPLETE** for the evaluated source path | `evaluate_field_alerts` flushes an `AlertEvent` with evidence, model version, confidence and horizon, adds an audit record, calls `route_alert_to_jobs`, then commits. Jobs, audit data and alert creation share the commit when routing is supplied. |
| Recipient resolution | **PARTIAL** | [Orchestrator](../../infosys/backend/app/services/notification_orchestrator.py) routes push to an owner’s active devices, SMS for critical or urgent without queued push, and email to opted-in owners and assigned supervisors after this change. Assignment scope is farmer-wide or specific to the alert field. Specific preferences override wildcard preferences. Severity and quiet hours apply. Critical alerts bypass quiet hours. |
| Queue and provider adapter | **PARTIAL** | [Worker](../../infosys/backend/app/services/notification_worker.py) claims queued or retrying jobs, dispatches through [provider adapters](../../infosys/backend/app/services/providers.py) and records attempts. Provider acceptance becomes `submitted`. Permanent push rejection can deactivate a device and cause SMS fallback subject to current preferences and consent. |
| Provider callbacks to final status | **PARTIAL** | [Notification API](../../infosys/backend/app/api/v1/endpoints/notifications.py) exposes Twilio and SendGrid webhooks under `/api/v1/webhooks`. They correlate provider events to jobs and persist a delivery event. Browser push has no delivery receipt or presentation acknowledgment in this implementation. |
| Alert interaction | **PARTIAL** | [Service worker](../../infosys/frontend/public/sw.js) calls `showNotification` and opens the alerts route. The “Acknowledge” button sends `ack=1` in the link, but the [alerts page](../../infosys/frontend/app/alerts/page.tsx) does not consume that query parameter. The in-app acknowledge button calls an API separately. |

## 2. Exact credential and configuration inventory

Status was checked in the workspace `.env`, shell, and running Compose API environment. The provider keys were absent from the workspace `.env` and shell. The table records presence inside the API container without disclosing any values. [.env.example](../../.env.example) is a template. [Docker Compose](../../docker-compose.yml) injects the main settings below. [config.py](../../infosys/backend/app/core/config.py) parses them through Pydantic Settings. The string fields have defaults and the API has no provider startup preflight.

| Environment variable | Purpose and runtime requirement | Downstream reader | Running API configuration | Startup validation |
| --- | --- | --- | --- | --- |
| `TWILIO_ACCOUNT_SID` | Required for SMS account authentication | `providers.py`, `notifications.py` health | Blank | No |
| `TWILIO_AUTH_TOKEN` | Required for SMS authentication and validating Twilio callbacks | `providers.py`, `notifications.py` | Blank | No |
| `TWILIO_FROM_NUMBER` | Required as sender if no Messaging Service SID is configured | `providers.py` | Blank | No |
| `TWILIO_MESSAGING_SERVICE_SID` | Alternative sender. Takes precedence over the from number | `providers.py` | Blank | No |
| `TWILIO_STATUS_CALLBACK_URL` | Optional for submission. Sets per-message callback URL and the exact URL used in signature verification. A Messaging Service can also supply its provider-side callback | `providers.py`, `notifications.py` | Blank | No |
| `TWILIO_DLT_ENTITY_ID` | Declared setting intended for DLT entity ID. Unused by the adapter | `config.py` only | Absent, blank default. Compose omits it | No |
| `TWILIO_DLT_TEMPLATE_ID` | Declared setting intended for DLT template ID. Unused by the adapter | `config.py` only | Absent, blank default. Compose omits it | No |
| `SENDGRID_API_KEY` | Required for Mail Send API authentication | `providers.py`, `notifications.py` health | Blank | No |
| `SENDGRID_FROM_EMAIL` | Required sender address under a verified sender identity | `providers.py`, `notifications.py` health | Blank | No |
| `SENDGRID_FROM_NAME` | Optional display name with a default | `providers.py` | Set via Compose, no workspace override | No |
| `SENDGRID_EVENT_WEBHOOK_SECRET` | Optional for sending. Required for verified webhook processing. Despite its name, the SDK expects the provider’s ECDSA **public verification key** | `providers.py`, `notifications.py` | Blank | No |
| `VAPID_PUBLIC_KEY` | Required by the browser subscription and provider adapter precheck | `providers.py`, `notifications.py`. `pushNotifications.ts` reads the API response | Blank | No |
| `VAPID_PRIVATE_KEY` | Required for server-side VAPID signing | `providers.py`, `notifications.py` health | Blank | No |
| `VAPID_SUBJECT` | Optional in code due to a development mailto default. Supply a valid operator contact for a live channel | `providers.py` | Set via Compose, no workspace override | No |

| Related runtime setting | Consumer and purpose | Running API configuration | Startup validation |
| --- | --- | --- | --- |
| `DATABASE_URL` | `database.py` primary relational engine for migrations, queue, alerts and preferences | Set. Read-only query reached Supabase PostgreSQL | Connection and DDL occur at import |
| `APP_BASE_URL` | `providers.py`, `notification_orchestrator.py`, `notification_worker.py` for notification links | Set via Compose, no workspace override | No URL validation |
| `NOTIFICATION_WORKER_ENABLED` | `main.py`, `notifications.py` for lifespan worker and health | Set via Compose, no workspace override | Boolean parsing only |
| `NOTIFICATION_MAX_ATTEMPTS` | `notification_worker.py` retry ceiling | Set via Compose, no workspace override | Integer parsing only |
| `NOTIFICATION_RETRY_BASE_SECONDS` | `notification_worker.py` retry delay base | Set via Compose, no workspace override | Integer parsing only |
| `NOTIFICATION_RETRY_MAX_SECONDS` | `notification_worker.py` retry delay cap | Set via Compose, no workspace override | Integer parsing only |

The VAPID publication endpoint reports configured based on the public key alone. The ops provider flags check credential presence. The Twilio flag can be true with no usable sender. None of these flags checks a key pair, sender verification, provider authentication, or delivery.

## 3. Provider integration evidence

### Web Push — PARTIAL

- [Browser helper](../../infosys/frontend/lib/pushNotifications.ts) checks browser capability, requests permission from a click, fetches the public VAPID key, registers `/sw.js` at scope `/`, reuses or creates a browser subscription, and posts endpoint, keys and expiration to the authenticated API. The server inserts or reactivates a subscription row per user and endpoint. The subscription list excludes keys.
- List, update and soft deletion scope records to the signed-in account. The worker now also checks the job recipient against subscription ownership. Endpoint registration is still per account and lacks proof of possession or a global uniqueness rule. A shared browser can reuse the origin’s existing subscription across accounts, and logout does not unbind it. The settings device action now deactivates only the selected server-side device record. The separate browser helper can also unsubscribe locally.
- Expiration is stored but unused during routing and dispatch. The service worker has no `pushsubscriptionchange` handler and the browser helper does not reconcile VAPID key rotation. A 404 or 410 from the push service is treated as permanent and the subscription is deactivated. A disabled push channel and deleted devices are checked separately.
- The adapter invokes `pywebpush.webpush` with the stored encryption material, VAPID private key, subject and a 3600-second TTL. Provider HTTP success maps to `submitted`. A browser receipt is **BLOCKED** by absent keys and the unhealthy API. An HTTPS origin or a browser-trusted localhost context is also required for the browser path.

### Twilio SMS — PARTIAL

- The adapter uses `twilio.rest.Client(...).messages.create`. It accepts an Indian 10-digit mobile and common Indian prefix formats, strips common separators, and accepts generic E.164-shaped input. The generic fallback permits some `+91` non-mobile values. Formatting does not establish assignability or ownership. A new or changed number no longer sets `phone_verified` from formatting alone.
- A Messaging Service SID takes precedence over `from_`. Temporary network errors, rate limits and most server errors retry. Most other 4xx errors fail. Invalid or opted-out destinations receive a special adapter result, but no inbound STOP reconciliation or confirmed provider opt-out persistence was found.
- Programmable Messaging status callbacks are correlated by Message SID. Delivery, failure and undelivered statuses update the job. A signature is checked using the Auth Token and expected URL when configured. Callback receipt and signature verification with a live Twilio account are **BLOCKED**. [Twilio status callbacks](https://www.twilio.com/docs/messaging/guides/track-outbound-message-status)
- **India domestic DLT is MISSING in the code.** Twilio describes separate international and domestic routes. The domestic route requires a DLT-registered company and sender ID, approved carrier templates and registration details. Neither declared DLT setting reaches the SDK call. The text varies by alert and uses a 306-character truncation, with no check that template structure and variable placement match an approved template. A configured Messaging Service alone would not establish route or template approval. The international route has different sender behavior and prerequisites. [Twilio India SMS guidelines](https://www.twilio.com/en-us/guidelines/in/sms) · [Twilio India sender registration](https://help.twilio.com/articles/21162166457755-Documents-Required-and-Instructions-to-Register-Your-Alphanumeric-Sender-ID-in-India)
- Before the change, initial routing required SMS consent, a phone and no local opt-out. Dispatch reused a queued destination without rechecking consent, and fallback could bypass channel preferences and quiet hours. The updated worker checks consent, destination and preference at dispatch and applies the preference to fallback scheduling. A dispatch already in progress can still race with withdrawal.

### SendGrid email — PARTIAL

- The adapter invokes `SendGridAPIClient(...).client.mail.send.post` with a plain-text body and escaped HTML template, severity, field details and an app link. It adds `notification_job_id` and `alert_id` as custom arguments. Template names in jobs are internal labels. No SendGrid dynamic template ID is used. A successful API response and message ID are submission evidence only.
- The app now resolves the farmer’s account address or an assigned supervisor’s account address after explicit opt-in. The worker rechecks current consent, destination, preferences and assignment. Existing accounts need to opt in again for email under the new schema. The sender address must be covered by a verified identity. Single Sender Verification can be used for testing. Domain Authentication is the documented production path. Both are **UNVERIFIED** for this account. [SendGrid sender identity](https://www.twilio.com/docs/sendgrid/for-developers/sending-email/sender-identity)
- Event Webhook batches correlate by the custom job ID or provider message ID prefix. Delivered, bounce, blocked, dropped and spam-report outcomes are handled, with unsubscribe updating a correlated recipient profile. Deferred events receive a provider status without a terminal job-state change. No comprehensive suppression synchronization, address-change verification, or separate group unsubscribe handling was found. Live webhook receipt and bounce handling are **BLOCKED**. [SendGrid webhook security](https://www.twilio.com/docs/sendgrid/for-developers/tracking-events/getting-started-event-webhook-security-features)

## 4. PostgreSQL and worker execution

| Check | Status | Evidence |
| --- | --- | --- |
| Actual primary PostgreSQL migrations | **COMPLETE** for original migrations | Read-only SQL through the running API container reached Supabase PostgreSQL 17.11. `m3_schema_migrations` recorded `001_m3_notifications.sql`, `002_m1_m2_hardening.sql`, and `003_weather_snapshot_columns.sql`. Catalog query confirmed `alert_events`, `field_alert_configs`, `notification_audit_logs`, `notification_delivery_events`, `notification_jobs`, `notification_preferences` and `push_subscriptions`. |
| New consent migration in actual primary | **BLOCKED** pending rollout | `004_notification_email_consent.sql` is a local change and was absent from the primary ledger. The audit query made no deployment or database writes. |
| Consent migration in isolated PostgreSQL | **COMPLETE** | On PostgreSQL 16.16 with migrations 001–003 already recorded, the application runner applied 004. A profile inserted before 004 retained `email_consent=false` after the migration. A second run applied no files. |
| Fresh database bootstrap | **BROKEN** by source order | [main.py](../../infosys/backend/app/main.py) invokes [the migration runner](../../infosys/backend/app/db/migrate.py) before `Base.metadata.create_all`. Migration 001 alters `profiles` and references `fields` before the ORM has a chance to create either on a blank database. The existing PostgreSQL test fixture creates ORM tables first and therefore does not test fresh startup or derive every table from SQL. |
| Persistence and worker on the running stack | **PARTIAL** | The primary schema and ledger were queryable. Compose initially reported the API running but unhealthy, while Web, ML and TimescaleDB showed healthy. The API container’s local `/health` request timed out. The final check showed all Compose services had exited. The worker setting was present, but running-stack dispatch and historical attempts remain **UNVERIFIED**. |
| Persistence and worker on isolated PostgreSQL | **COMPLETE** for stated mock scope | Saved preferences and a push subscription were read from a new session. Forecast fixture evaluation persisted thresholds and an alert. A worker claim excluded jobs already claimed by another session. A revoked email job did not call its adapter. A mock 503 exhausted the configured retries and persisted `dead_letter`. One pass of the actual worker loop persisted `submitted` for a mock-accepted push. |
| Queue mechanics | **PARTIAL** | Code uses a committed claim with PostgreSQL `FOR UPDATE SKIP LOCKED`, retry backoff and jitter, five default attempts, terminal `failed` or `dead_letter`, and five-minute stale-processing recovery. Recovery and provider calls can race, and provider sends are outside the claim transaction. |
| Idempotency and ordering | **PARTIAL** | Unique queue keys and provider event keys handle sequential duplicates. Alert deduplication and insertion use read-before-write and lack a concurrency-safe active-alert constraint. A callback can arrive before correlation is committed, and terminal statuses have no monotonic transition guard. After an ambiguous provider response or a worker crash between submission and commit, duplicate external sends remain possible. |
| Delivery status reporting | **BROKEN** for confirmed-delivery metrics | Ops and supervisor summaries count `submitted` alongside `delivered`. Push can remain `submitted` after provider acceptance. Low-level job state distinguishes the two, but the aggregate cannot substantiate confirmed delivery. |

## 5. Tests and real delivery results

The workspace's ignored `infosys/backend/tests/test_m3_notifications.py` passed **5 of 5** on the baseline from `ec9e6c4` against disposable PostgreSQL. It passed **5 of 5** on the final backend with one temporary fixture adjustment to explicitly opt in the test supervisor, which the original fixture did not do. The fixture was supplied only to the isolated test process. The worker test in that suite only asserts the first retry. An additional dummy-data check exercised exhaustion, persistence, opt-out and the worker loop. The frontend type check and service-worker JavaScript syntax check passed. Interactive onboarding and service-worker registration in a browser remain **UNVERIFIED**.

The PostgreSQL runs used locally cached images, no external network, read-only source, a Unix socket to disposable PostgreSQL and dummy recipients. The callback tests use unsigned synthetic requests with verification settings empty. They exercise state transitions and duplicate handling, with signed callback behavior and provider SDK network calls outside their scope.

No live provider API was called and no notification was sent to a real recipient. At audit time no channel had valid credentials and no live recipient was explicitly authorized.

| Evidence level | Web Push | Twilio SMS | SendGrid email |
| --- | --- | --- | --- |
| Unit test passed | **UNVERIFIED** for adapter-specific unit coverage | **COMPLETE** for Indian number normalization assertions | **COMPLETE** for a template helper assertion |
| Mock integration passed | **COMPLETE** for queued jobs, mock 410 deactivation, retries and a mock acceptance | **COMPLETE** for mocked retry, fallback and unsigned status callback tests | **COMPLETE** for consent, routing, and unsigned delivered-event handling |
| Provider API accepted | **BLOCKED**, no VAPID pair | **BLOCKED**, no account credentials or sender | **BLOCKED**, no API key or sender |
| Provider delivery confirmed | **BLOCKED**, no live submission. Browser receipt is the app-level evidence required | **BLOCKED**, no live status callback or handset evidence | **BLOCKED**, no live delivery event or mailbox evidence |
| Browser notification visibly received | **BLOCKED**, no live send or authorized subscribed test browser | Outside the SMS channel | Outside the email channel |

## 6. Onboarding status

| Capability | Before review | Changes and remaining scope |
| --- | --- | --- |
| Farmer mobile | **PARTIAL**. Settings accepted a phone and incorrectly marked formatting as verification | Optional in the new setup. Required only if the user elects SMS. Editing the number clears the SMS selection until opted in again. **MISSING** phone ownership verification. |
| Farmer email | **PARTIAL**. Required Supabase login email was collected, but farmers were not routed email | An alert address is optional. Opting in uses the existing account email. No new mandatory contact field is added. Supabase email/password signup still independently requires an email identifier. Alternate alert email and passwordless or email-free accounts are **MISSING**. |
| Preferences and explicit SMS/email consent | SMS **PARTIAL**, email consent **MISSING** | A successful login from the registration flow offers skippable alert setup in Settings. SMS and email have explicit opt-in, and email consent defaults false for existing and new profiles. The email checkbox identifies the destination. Preferences can also be edited by existing users in Settings. |
| Browser push | **PARTIAL**. Device opt-in was available from Settings | The same click-to-subscribe control is available to farmers during setup. Registration, permission and delivery in a real browser are **BLOCKED** in the running stack. |
| Supervisor preferences | **PARTIAL**. Supervisor assignment routing existed, but Settings presented the same channels to all roles | Supervisors and admins see email preferences for assigned fields with severity and quiet-hour controls. Role is server-provided. No public supervisor self-assignment is added. Provisioned supervisors can use Settings directly. |

## 7. Security and consent gaps

| Finding | Status | Required property |
| --- | --- | --- |
| Webhook authentication fails open with missing verification settings | **BROKEN** in source | The current handlers process unsigned events when the matching verification setting is absent. Require verification before persisting status changes. Validate correlation against channel, provider and destination. SendGrid accepts a custom job ID and a prefix match as a fallback. |
| Push endpoint trust and shared device ownership | **PARTIAL** in source | An authenticated request supplies the outbound URL. The code enforces only an HTTPS prefix in production and does not validate it as an approved push-service endpoint or control egress. Restrict destinations and redirects, prevent access to internal addresses, and bind subscription ownership to the appropriate browser/account lifecycle. |
| Assignment scoping of manual operations | **BROKEN** in source | Manual job retry and some alert actions allow broad role-based access outside explicitly assigned fields. Apply assignment checks consistently at the action boundary. |
| Phone and consent provenance | **PARTIAL** | Explicit consent and preference updates are persisted with an audit event. Pre-existing `phone_verified` flags may reflect only formatting. There is no independent number ownership proof, consent text versioning, inbound STOP handling, or provider suppression reconciliation. |
| Notification and delivery data handling | **PARTIAL** | Jobs store destinations and payloads, callback records store raw provider payloads, and adapter errors may contain recipient or endpoint details. Review retention and redaction. This change excludes notification, alert and related API responses from the shared service-worker cache. |
| Runtime visibility | **PARTIAL** | Worker batch errors are swallowed by the loop and the normal health route does not report worker liveness. The ops health route accepts any authenticated user and returns global aggregate statistics. |

## 8. Remaining blockers

1. Restore API health and roll out the consent migration with the corresponding application code. Verify worker liveness in the running stack independently of the process and web health checks.
2. Wire real ML output to a persisted, field-scoped prediction and evaluator. Exercise the normal application entry point before a live end-to-end send.
3. Provision validated VAPID, Twilio and SendGrid settings. For domestic India SMS, establish the approved route, sender and template. Configure verified, fail-closed callbacks and verify the SendGrid sender identity.
4. Resolve the push endpoint and ownership gaps, callback ordering and authentication gaps, and delivery metrics misclassification before relying on external notifications.
5. Once a channel is configured, authorize one intended recipient for that channel. Record separate evidence for API acceptance, provider delivery and, for Web Push, visible receipt in that recipient’s browser.
