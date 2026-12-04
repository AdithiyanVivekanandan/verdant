<script lang="ts">
  import type { DecisionHistoryItem, FieldDecision } from '$lib/types';
  import Icon from './Icon.svelte';

  let {
    decision,
    history = []
  }: {
    decision: FieldDecision;
    history?: DecisionHistoryItem[];
  } = $props();

  let showHistory = $state(false);

  const awcPct = $derived(decision.awc?.available_water_pct ?? null);
  const provenanceStyle = $derived.by(() => {
    const eng = decision.provenance?.engine || 'fao56_rule_based';
    if (eng === 'hybrid_ml_fao56' || eng === 'validated_ml') {
      return 'bg-[#eef6ee] text-[#1f5c35] border-[#c4dfc6]';
    }
    if (eng === 'fallback_insufficient_data') {
      return 'bg-[#fef6ec] text-[#9b5b13] border-[#eed4b0]';
    }
    return 'bg-[#eef5fa] text-[#1f5278] border-[#c7dfef]';
  });

  const awcBarColor = $derived.by(() => {
    if (awcPct === null) return 'bg-[var(--border-subtle)]';
    if (awcPct >= 65) return 'bg-[#2a7a47]';
    if (awcPct >= 35) return 'bg-[#d98c24]';
    return 'bg-[#c44536]';
  });

  const steps = $derived.by(() => {
    const rb = decision.reasoning_breakdown;
    if (!rb) return [];
    return [
      { num: 1, step: rb.soil_water_balance },
      { num: 2, step: rb.crop_physiological_demand },
      { num: 3, step: rb.weather_forecast_influence },
      { num: 4, step: rb.historical_inputs }
    ];
  });

  const act = $derived(decision.reasoning_breakdown?.recommended_action ?? null);

  function fmtDate(iso: string): string {
    try {
      return new Date(iso).toLocaleString(undefined, {
        month: 'short',
        day: 'numeric',
        hour: '2-digit',
        minute: '2-digit'
      });
    } catch {
      return iso;
    }
  }
</script>

{#if decision.awc || decision.reasoning_breakdown}
  <section
    id="irrigation-intelligence"
    class="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-5 shadow-[var(--shadow-card)] space-y-5"
  >
    <!-- Header & Scientific Provenance -->
    <div class="flex flex-wrap items-start justify-between gap-3 border-b border-[var(--border-subtle)] pb-4">
      <div>
        <div class="flex items-center gap-2">
          <Icon name="droplets" size={18} className="text-[var(--accent-forest)]" />
          <h2 class="text-[18px] font-semibold tracking-tight text-[var(--text-primary)]">
            Irrigation Intelligence &amp; Scientific Reasoning
          </h2>
        </div>
        <p class="text-[13px] text-[var(--text-secondary)] mt-0.5">
          {decision.field_name} · {decision.crop_type} ({decision.growth_stage}) ·
          <span class={decision.eligible_for_recommendation ? 'text-[#1f5c35] font-medium' : 'text-[#9b5b13] font-medium'}>
            {decision.eligible_for_recommendation ? 'Eligible for volume advice' : 'Volume advice paused'}
          </span>
        </p>
      </div>

      {#if decision.provenance}
        <span class={`inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-[12px] font-semibold ${provenanceStyle}`}>
          <Icon name="cpu" size={13} />
          {decision.provenance.label}
        </span>
      {/if}
    </div>

    <!-- A. Available Water Capacity (AWC) Score & Soil Parameters -->
    {#if decision.awc}
      <div class="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-page)] p-4 space-y-3">
        <div class="flex flex-wrap items-baseline justify-between gap-2">
          <div>
            <p class="text-[11px] font-semibold uppercase tracking-wider text-[var(--text-muted)]">
              Available Water Capacity (AWC)
            </p>
            <div class="flex items-baseline gap-2.5 mt-1">
              <span class="text-[28px] font-bold tracking-tight text-[var(--text-primary)]">
                {awcPct !== null ? `${awcPct}%` : '—'}
              </span>
              <span class="text-[13px] text-[var(--text-secondary)]">
                Plant-available water remaining · <strong>{decision.awc.status_label}</strong>
              </span>
            </div>
          </div>
          <span class="inline-flex items-center gap-1.5 rounded-full border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-[12px] text-[var(--text-secondary)]">
            <Icon name="activity" size={12} />
            {decision.awc.measurement_source_label}
          </span>
        </div>

        <!-- Gauge Bar -->
        <div>
          <div class="h-3 w-full overflow-hidden rounded-full bg-[#e6ece5]">
            <div
              class={`h-full transition-all duration-300 ${awcBarColor}`}
              style={`width: ${awcPct !== null ? Math.max(4, Math.min(100, awcPct)) : 0}%`}
            ></div>
          </div>
          <div class="mt-1.5 flex justify-between text-[11px] text-[var(--text-muted)]">
            <span>Wilting point: {decision.awc.wilting_point_pct}%</span>
            <span>Root depth: {decision.awc.root_depth_m.toFixed(2)} m</span>
            <span>Field capacity: {decision.awc.field_capacity_pct}%</span>
          </div>
        </div>

        <!-- Compact Soil Parameter Table -->
        <div class="grid grid-cols-2 sm:grid-cols-5 gap-2 pt-2 border-t border-[var(--border-subtle)] text-[12px]">
          <div class="rounded-lg bg-[var(--bg-surface)] px-3 py-2 border border-[var(--border-subtle)]">
            <p class="text-[var(--text-muted)]">Current moisture</p>
            <p class="font-semibold text-[var(--text-primary)] mt-0.5">
              {decision.awc.current_moisture_pct != null ? `${decision.awc.current_moisture_pct.toFixed(1)}%` : '—'}
            </p>
          </div>
          <div class="rounded-lg bg-[var(--bg-surface)] px-3 py-2 border border-[var(--border-subtle)]">
            <p class="text-[var(--text-muted)]">Wilting point</p>
            <p class="font-semibold text-[var(--text-primary)] mt-0.5">{decision.awc.wilting_point_pct}%</p>
          </div>
          <div class="rounded-lg bg-[var(--bg-surface)] px-3 py-2 border border-[var(--border-subtle)]">
            <p class="text-[var(--text-muted)]">Field capacity</p>
            <p class="font-semibold text-[var(--text-primary)] mt-0.5">{decision.awc.field_capacity_pct}%</p>
          </div>
          <div class="rounded-lg bg-[var(--bg-surface)] px-3 py-2 border border-[var(--border-subtle)]">
            <p class="text-[var(--text-muted)]">Available water</p>
            <p class="font-semibold text-[var(--text-primary)] mt-0.5">
              {awcPct !== null ? `${awcPct}%` : '—'}
            </p>
          </div>
          <div class="rounded-lg bg-[var(--bg-surface)] px-3 py-2 border border-[var(--border-subtle)] col-span-2 sm:col-span-1">
            <p class="text-[var(--text-muted)]">Deficit to FC</p>
            <p class="font-semibold text-[var(--text-primary)] mt-0.5">
              {decision.awc.deficit_to_fc_pct != null ? `${decision.awc.deficit_to_fc_pct.toFixed(1)} pp` : '—'}
            </p>
          </div>
        </div>
      </div>
    {/if}

    <!-- B. Four-Part Scientific Reasoning Behind This Recommendation -->
    {#if decision.reasoning_breakdown}
      <div class="space-y-3">
        <h3 class="text-[14px] font-semibold text-[var(--text-primary)]">
          Scientific reasoning behind this recommendation
        </h3>
        <div class="grid grid-cols-1 md:grid-cols-2 gap-3">
          {#each steps as item}
            <div class="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-page)] p-3.5 space-y-1.5">
              <div class="flex items-center gap-2">
                <span class="inline-flex h-5 w-5 items-center justify-center rounded-full bg-[var(--accent-forest)] text-[11px] font-bold text-white">
                  {item.num}
                </span>
                <p class="text-[13px] font-semibold text-[var(--text-primary)]">{item.step.title}</p>
              </div>
              <p class="text-[11px] font-medium text-[var(--accent-forest)]">{item.step.question_answered}</p>
              <p class="text-[13px] text-[var(--text-primary)] leading-snug">{item.step.summary}</p>
              <p class="text-[12px] text-[var(--text-secondary)] leading-snug">{item.step.detail}</p>
            </div>
          {/each}
        </div>

        <!-- Recommended Action Box -->
        {#if act}
        <div class="rounded-xl border border-[#b9d6be] bg-[#f2f8f3] p-4 space-y-2.5">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div>
              <p class="text-[11px] font-semibold uppercase tracking-wider text-[#1f5c35]">Recommended action</p>
              <div class="flex flex-wrap items-baseline gap-3 mt-0.5">
                <span class="text-[24px] font-bold text-[#143d23]">
                  {act.depth_mm > 0 ? `${act.depth_mm.toFixed(1)} mm` : '0 mm (Hold)'}
                </span>
                {#if act.volume_litres > 0}
                  <span class="text-[15px] font-semibold text-[#1f5c35]">
                    · {Math.round(act.volume_litres).toLocaleString()} L total
                  </span>
                {/if}
              </div>
            </div>
            <span class="rounded-lg bg-white/80 border border-[#c4dfc6] px-2.5 py-1 text-[12px] font-medium text-[#143d23]">
              {decision.decision_label}
            </span>
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-3 gap-2 text-[12px] text-[#1c422a]">
            <div><strong>Best window:</strong> {act.best_window}</div>
            <div>
              <strong>Duration:</strong>
              {act.duration_minutes != null ? `~${Math.round(act.duration_minutes)} min` : 'Based on pump flow rate'}
            </div>
            <div><strong>Next soil check:</strong> Within {act.next_check_hours} hours</div>
          </div>

          <p class="text-[12px] text-[#285337] border-t border-[#d1e7d5] pt-2">
            <strong>If you wait:</strong> {act.wait_consequence}
          </p>
        </div>
        {/if}
      </div>
    {/if}

    <!-- C. Provenance Note & D. Decision History -->
    <div class="flex flex-wrap items-center justify-between gap-2 pt-1 text-[12px] text-[var(--text-secondary)]">
      <span>{decision.provenance?.note}</span>
      {#if history.length > 0}
        <button
          type="button"
          class="font-medium text-[var(--accent-forest)] hover:underline"
          onclick={() => (showHistory = !showHistory)}
        >
          {showHistory ? 'Hide decision history' : `Decision history (${history.length})`}
        </button>
      {/if}
    </div>

    {#if showHistory && history.length > 0}
      <div class="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-page)] p-3 space-y-2">
        <p class="text-[12px] font-semibold text-[var(--text-primary)]">Recent recommendation changes</p>
        <div class="divide-y divide-[var(--border-subtle)]">
          {#each history as h}
            <div class="py-2 flex flex-wrap items-center justify-between gap-2 text-[12px]">
              <div>
                <span class="font-medium text-[var(--text-primary)]">{h.decision_label}</span>
                <span class="text-[var(--text-secondary)]">
                  · {h.current_moisture_pct != null ? `${h.current_moisture_pct.toFixed(1)}%` : '—'}
                  {h.awc_pct != null ? ` (AWC ${Math.round(h.awc_pct)}%)` : ''}
                  {h.recommended_mm > 0 ? ` → ${h.recommended_mm.toFixed(1)} mm` : ''}
                </span>
              </div>
              <span class="text-[11px] text-[var(--text-muted)]">{fmtDate(h.created_at)}</span>
            </div>
          {/each}
        </div>
      </div>
    {/if}
  </section>
{/if}
