<script lang="ts">
  import { onMount } from 'svelte';
  import Icon from '$lib/components/Icon.svelte';
  import { api, ApiError } from '$lib/api';
  import type { AIDiagnosticsResponse, ModelStatus } from '$lib/types';

  let model = $state<ModelStatus | null>(null);
  let aiDiag = $state<AIDiagnosticsResponse | null>(null);
  let opsSummary = $state<any | null>(null);
  let m2Bench = $state<any | null>(null);
  let runningAudit = $state(false);
  let loading = $state(true);
  let error = $state('');

  async function loadDiagnostics() {
    loading = true;
    error = '';
    try {
      const [mRes, aRes, oRes, bRes] = await Promise.all([
        api.get<ModelStatus>('/api/v1/ml/models/status'),
        api.get<AIDiagnosticsResponse>('/api/v1/copilot/diagnostics'),
        api.get<any>('/api/v1/ops/summary').catch(() => null),
        api.get<any>('/api/v1/ml/benchmark').catch(() => null)
      ]);
      model = mRes;
      aiDiag = aRes;
      opsSummary = oRes;
      m2Bench = bRes;
    } catch (err: any) {
      error = err instanceof ApiError ? err.message : 'Unable to load diagnostics.';
    } finally {
      loading = false;
    }
  }

  async function runOpsAuditNow() {
    runningAudit = true;
    try {
      opsSummary = await api.post<any>('/api/v1/ops/audit-run', {});
    } catch (err: any) {
      error = err instanceof ApiError ? err.message : 'Audit failed.';
    } finally {
      runningAudit = false;
    }
  }

  onMount(loadDiagnostics);
</script>

<svelte:head>
  <title>System diagnostics - Verdant</title>
</svelte:head>

<div class="mx-auto max-w-4xl space-y-6">
  <div class="flex items-end justify-between pb-4 border-b border-[var(--border-hairline)]">
    <div>
      <a href="/settings" class="inline-flex items-center gap-1.5 text-[12px] text-[var(--text-secondary)] hover:text-[var(--accent)] mb-1">
        <Icon name="arrow-left" size={13} />
        <span>Settings</span>
      </a>
      <h1 class="text-[22px] font-semibold tracking-[-0.02em] text-[var(--text-primary)]">System diagnostics</h1>
      <p class="text-[13px] text-[var(--text-secondary)] mt-0.5">
        Runtime health of AI orchestrator, voice WebSocket hub, weather provider, and Random Forest model
      </p>
    </div>

    <button type="button" onclick={loadDiagnostics} disabled={loading} class="v-btn-secondary min-h-[44px] px-4 text-[13px]">
      <Icon name="refresh-cw" size={14} />
      <span>Refresh</span>
    </button>
  </div>

  {#if error}
    <div role="alert" class="rounded-lg border border-[color-mix(in_srgb,var(--status-danger-text)_30%,transparent)] bg-[var(--status-danger-bg)] p-4 text-[13.5px] text-[var(--status-danger-text)]">
      {error}
    </div>
  {/if}

  {#if loading}
    <div class="v-card h-56 bg-[var(--bg-raised)]"></div>
  {:else}
    {#if aiDiag}
      <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
        <div class="v-card p-5 space-y-3">
          <div class="flex items-center justify-between">
            <h2 class="text-[14px] font-semibold text-[var(--text-primary)]">AI orchestrator providers</h2>
            <span class="px-2 py-0.5 rounded text-[11px] font-mono bg-[var(--status-ok-bg)] text-[var(--status-ok-text)]">
              Active
            </span>
          </div>
          <dl class="space-y-2 text-[12.5px]">
            <div class="flex justify-between">
              <dt class="text-[var(--text-secondary)]">Sarvam AI cloud</dt>
              <dd class="font-mono text-[var(--text-primary)]">
                {aiDiag.llm_providers.sarvam_cloud_configured ? `Configured (${aiDiag.llm_providers.sarvam_model})` : 'Not configured'}
              </dd>
            </div>
            <div class="flex justify-between">
              <dt class="text-[var(--text-secondary)]">Local Ollama</dt>
              <dd class="font-mono {aiDiag.llm_providers.ollama_online ? 'text-[var(--status-ok-text)]' : 'text-[var(--status-warn-text)]'}">
                {aiDiag.llm_providers.ollama_online ? 'Online' : 'Unavailable'}
              </dd>
            </div>
            <div class="flex justify-between">
              <dt class="text-[var(--text-secondary)]">Primary / secondary</dt>
              <dd class="font-mono text-[var(--text-primary)]">
                {aiDiag.llm_providers.ollama_primary_model || '—'} · {aiDiag.llm_providers.ollama_secondary_model || '—'}
              </dd>
            </div>
            <div class="flex justify-between">
              <dt class="text-[var(--text-secondary)]">Deterministic fallback</dt>
              <dd class="font-mono text-[var(--status-ok-text)]">
                {aiDiag.llm_providers.deterministic_fallback ? 'Enabled' : 'Disabled'}
              </dd>
            </div>
          </dl>
        </div>

        <div class="v-card p-5 space-y-3">
          <div class="flex items-center justify-between">
            <h2 class="text-[14px] font-semibold text-[var(--text-primary)]">Voice & weather telemetry</h2>
            <span class="px-2 py-0.5 rounded text-[11px] font-mono bg-[var(--accent-soft)] text-[var(--accent)]">
              {aiDiag.voice_provider.active_provider}
            </span>
          </div>
          <dl class="space-y-2 text-[12.5px]">
            <div class="flex justify-between">
              <dt class="text-[var(--text-secondary)]">Weather service</dt>
              <dd class="font-mono text-[var(--text-primary)]">
                {aiDiag.weather_provider.name} ({aiDiag.weather_provider.configured ? 'configured' : 'no key'})
              </dd>
            </div>
            <div class="flex justify-between">
              <dt class="text-[var(--text-secondary)]">Voice turn samples</dt>
              <dd class="font-mono tabular-nums text-[var(--text-primary)]">
                {aiDiag.voice_latency.sample_count}
              </dd>
            </div>
            <div class="flex justify-between">
              <dt class="text-[var(--text-secondary)]">Voice latency p50 / p95</dt>
              <dd class="font-mono tabular-nums text-[var(--text-primary)]">
                {aiDiag.voice_latency.p50_total_turn_ms} ms / {aiDiag.voice_latency.p95_total_turn_ms} ms
              </dd>
            </div>
            <div class="flex justify-between">
              <dt class="text-[var(--text-secondary)]">First-audio p50</dt>
              <dd class="font-mono tabular-nums text-[var(--text-primary)]">
                {aiDiag.voice_latency.p50_first_audio_ms} ms
              </dd>
            </div>
          </dl>
        </div>
      </div>
    {/if}

    {#if model}
      <div class="v-card p-5 space-y-4">
        <div class="flex items-center justify-between gap-4">
          <div>
            <h2 class="text-[15px] font-semibold text-[var(--text-primary)]">Random Forest 24h moisture model</h2>
            <p class="text-[12.5px] text-[var(--text-secondary)] mt-0.5">{model.note}</p>
          </div>
          <span class="px-2.5 py-0.5 rounded text-[11.5px] font-mono {model.status === 'validated'
            ? 'bg-[var(--status-ok-bg)] text-[var(--status-ok-text)]'
            : 'bg-[var(--status-warn-bg)] text-[var(--status-warn-text)]'}">
            {model.status}
          </span>
        </div>

        <dl class="grid grid-cols-2 sm:grid-cols-4 gap-3 text-[12.5px]">
          <div class="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-page)] p-3">
            <dt class="text-[var(--text-muted)]">Active predictor</dt>
            <dd class="font-mono text-[var(--text-primary)] font-medium mt-0.5 truncate">{model.active_predictor}</dd>
          </div>
          <div class="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-page)] p-3">
            <dt class="text-[var(--text-muted)]">Training samples</dt>
            <dd class="font-mono tabular-nums text-[var(--text-primary)] font-medium mt-0.5">{model.training_samples ?? 0}</dd>
          </div>
          <div class="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-page)] p-3">
            <dt class="text-[var(--text-muted)]">Validation span</dt>
            <dd class="font-mono tabular-nums text-[var(--text-primary)] font-medium mt-0.5">
              {model.minimum_production_requirements.actual_span_days} days
            </dd>
          </div>
          <div class="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-page)] p-3">
            <dt class="text-[var(--text-muted)]">Version</dt>
            <dd class="font-mono text-[var(--text-primary)] font-medium mt-0.5">{model.model_version || '—'}</dd>
          </div>
        </dl>
      </div>
    {/if}

    {#if opsSummary || m2Bench}
      <div class="v-card p-5 space-y-4">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 class="text-[15px] font-semibold text-[var(--text-primary)]">Continuous Operations: Drift, Freshness &amp; Feedback</h2>
            <p class="text-[12.5px] text-[var(--text-secondary)] mt-0.5">
              Live telemetry shift checks, verified knowledge audit, and consented farmer outcome signals
            </p>
          </div>
          <button
            type="button"
            onclick={runOpsAuditNow}
            disabled={runningAudit}
            class="v-btn-secondary min-h-[40px] px-3.5 text-[12.5px]"
          >
            <Icon name="activity" size={14} />
            <span>{runningAudit ? 'Auditing...' : 'Run Live Audit'}</span>
          </button>
        </div>

        {#if opsSummary}
          <dl class="grid grid-cols-1 sm:grid-cols-3 gap-3 text-[12.5px]">
            <div class="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-page)] p-3 space-y-1">
              <dt class="text-[var(--text-muted)]">Model drift check</dt>
              <dd class="font-mono font-semibold {opsSummary.drift_report?.drift_detected ? 'text-[var(--status-warn-text)]' : 'text-[var(--status-ok-text)]'}">
                {opsSummary.drift_report?.status || 'unknown'}
              </dd>
              <p class="text-[11.5px] text-[var(--text-secondary)] leading-snug">{opsSummary.drift_report?.summary}</p>
            </div>

            <div class="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-page)] p-3 space-y-1">
              <dt class="text-[var(--text-muted)]">Knowledge source freshness</dt>
              <dd class="font-mono font-semibold text-[var(--text-primary)]">
                {opsSummary.knowledge_freshness?.fresh_count ?? 0} / {opsSummary.knowledge_freshness?.total_sources ?? 0} fresh
              </dd>
              <p class="text-[11.5px] text-[var(--text-secondary)] leading-snug">
                Stale &gt;180d: {opsSummary.knowledge_freshness?.stale_count ?? 0} · Aging: {opsSummary.knowledge_freshness?.aging_count ?? 0}
              </p>
            </div>

            <div class="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-page)] p-3 space-y-1">
              <dt class="text-[var(--text-muted)]">Consented outcome feedback</dt>
              <dd class="font-mono font-semibold text-[var(--text-primary)]">
                {opsSummary.feedback_count ?? 0} logged ({opsSummary.helpful_rate_pct ?? 0}% helpful)
              </dd>
              <p class="text-[11.5px] text-[var(--text-secondary)] leading-snug">
                Consent opt-in: {opsSummary.feedback_consent ? 'Granted' : 'Off'} · Retrain pool: {opsSummary.consented_samples_count ?? 0}
              </p>
            </div>
          </dl>
        {/if}

        {#if m2Bench}
          <div class="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-raised)] px-3.5 py-2.5 text-[12px] flex flex-wrap items-center justify-between gap-2">
            <span class="text-[var(--text-secondary)]">
              Milestone 2 Promoted Model: <strong class="text-[var(--text-primary)] font-mono">{m2Bench.promoted_primary_model}</strong>
              (Run <span class="font-mono">{m2Bench.promoted_production_run_id}</span>)
            </span>
            <span class="font-mono text-[var(--accent)]">
              Timing Acc {Math.round((m2Bench.timing_classifier?.accuracy || 0) * 100)}% · {m2Bench.total_samples} trial rows
            </span>
          </div>
        {/if}
      </div>
    {/if}
  {/if}
</div>
