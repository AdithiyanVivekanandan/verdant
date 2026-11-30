<script lang="ts">
  import { onMount } from 'svelte';
  import Icon from '$lib/components/Icon.svelte';
  import { currentLanguage } from '$lib/i18n';
  import { pt, formatTimeAgoIso } from '$lib/plainLanguage';
  import type { FarmDecisionOverview } from '$lib/types';

  let copy = $derived(pt($currentLanguage));
  let cachedOverview: FarmDecisionOverview | null = $state(null);
  let cachedAt: string | null = $state(null);

  onMount(() => {
    try {
      for (let i = 0; i < localStorage.length; i++) {
        const key = localStorage.key(i);
        if (key && key.startsWith('verdant_cache_v1:') && key.endsWith('/api/v1/decision/farm')) {
          const parsed = JSON.parse(localStorage.getItem(key) || 'null');
          if (parsed?.data?.decisions) {
            cachedOverview = parsed.data;
            cachedAt = parsed.savedAt || null;
            break;
          }
        }
      }
    } catch {
      // Ignore storage read errors.
    }
  });
</script>

<svelte:head>
  <title>{copy.offlineBannerTitle} - Verdant</title>
</svelte:head>

<main class="flex min-h-screen flex-col items-center justify-center gap-5 px-4 py-8 bg-[var(--bg-page)] text-[var(--text-primary)]">
  <div class="w-full max-w-lg v-card p-6 text-center space-y-4">
    <div class="mx-auto flex h-14 w-14 items-center justify-center rounded-xl bg-[var(--status-warn-bg)] text-[var(--status-warn-text)] border border-[var(--border-hairline)]">
      <Icon name="wifi-off" size={26} />
    </div>

    <h1 class="text-[20px] font-semibold tracking-[-0.02em] text-[var(--text-primary)]">
      {copy.offlineBannerTitle}
    </h1>

    <p class="text-[14px] text-[var(--text-secondary)] leading-relaxed">
      {copy.offlineBannerBody}
    </p>

    {#if cachedOverview && cachedOverview.decisions?.length}
      <div class="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-raised)] p-4 text-left space-y-2.5">
        <div class="flex items-center justify-between gap-2 text-[12px] text-[var(--text-muted)]">
          <span>{copy.cachedDataWarning}</span>
          {#if cachedAt}
            <span class="font-mono tabular-nums">{formatTimeAgoIso(cachedAt, $currentLanguage)}</span>
          {/if}
        </div>
        <div class="divide-y divide-[var(--border-hairline)]">
          {#each cachedOverview.decisions as d}
            <div class="py-2 flex items-center justify-between gap-2">
              <div class="min-w-0">
                <p class="text-[13.5px] font-semibold text-[var(--text-primary)] truncate">{d.field_name}</p>
                <p class="text-[12px] text-[var(--text-secondary)] truncate">{d.status_label || d.decision_label}</p>
              </div>
              <span class="font-mono text-[13px] font-semibold tabular-nums text-[var(--text-primary)] shrink-0">
                {d.current_moisture != null ? `${d.current_moisture.toFixed(1)}%` : '—'}
              </span>
            </div>
          {/each}
        </div>
      </div>
    {/if}

    <div class="pt-1 flex justify-center">
      <a href="/" class="v-btn-primary min-h-[46px] px-5 text-[14px]">
        <Icon name="refresh-cw" size={16} />
        <span>{copy.retryLabel}</span>
      </a>
    </div>
  </div>
</main>
