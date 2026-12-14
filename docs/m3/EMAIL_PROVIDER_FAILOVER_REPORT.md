# Email provider failover

## Submission and delivery

`email_providers.py` implements the provider interface. The default primary is SendGrid and the fallback is Resend. Server-side environment variables control provider names, failover, sender settings, and signing keys. `notification_orchestrator.py` builds Verdant messages from persisted alerts, fields, profile consent, and assigned supervisors. Provider acceptance and later delivery are represented separately.

`notification_worker.py` atomically claims PostgreSQL queue records with `FOR UPDATE SKIP LOCKED`. A definitive rejection, authentication or configuration failure, rate limit, or classified provider availability failure can use the configured fallback. A timeout or ambiguous submission enters `reconcile` and cannot be claimed for automatic send. Recovery retries a claim interrupted before submission. A crash after the durable submission marker puts the job in reconciliation. Signed events can repair a matching unresolved job. Unresolved submissions are retained for investigation.

Retryable jobs use exponential backoff with jitter and provider retry timing, then move to the dead-letter state when their attempt budget is exhausted. Logical IDs, provider IDs, attempts, submission states, and delivery events persist in `notification_jobs`, `notification_provider_attempts`, `notification_delivery_events`, and `notification_audit_logs`. Webhooks use the provider's signing scheme. Event identifiers are unique per provider, and a callback cannot regress a terminal state to acceptance or delay.

## Verification

| Path | Evidence | Status |
| --- | --- | --- |
| SendGrid acceptance, rejection and authentication failure | SDK adapter fixtures assert accepted ID, fallback, and primary circuit behavior | VERIFIED locally |
| Resend fallback and lack of providers | SDK adapter fixtures and isolated Compose worker. The live worker retained an email job as `retrying` with `CONFIGURATION_ERROR` | VERIFIED locally |
| Timeout, crash recovery, concurrent workers | PostgreSQL tests verify unresolved submission hold, recovery, and row-lock skipping from a second connection | VERIFIED locally |
| Delivery, duplicate, forged and out-of-order callbacks | Generated SendGrid ECDSA signature and Resend Svix HMAC fixtures. Signed events update job state and persist one event per provider/event ID | VERIFIED locally |
| Real SendGrid, Resend and mailbox delivery | Both providers reported unconfigured in the deployed API. No configured sender or authorized live recipient was available. Both live tests skipped | BLOCKED |

This architecture does not provide exactly-once delivery. Reconciliation for callbacks without a matching provider message or job ID remains operational work. Attempt history for a process crash mid-submission may stop at the job's durable submission marker. A previously embedded Resend credential-like default was removed. Its validity and revocation status could not be verified locally.
