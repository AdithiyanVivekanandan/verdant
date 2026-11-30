<script lang="ts">
  import { onMount } from 'svelte';
  import Icon from '$lib/components/Icon.svelte';
  import FieldOverviewCard from '$lib/components/FieldOverviewCard.svelte';
  import { api, ApiError } from '$lib/api';
  import { currentLanguage } from '$lib/i18n';
  import { pt, resolveStatusCode } from '$lib/plainLanguage';
  import type { FarmDecisionOverview, FieldDecision } from '$lib/types';

  let decisions = $state<FieldDecision[]>([]);
  let loading = $state(true);
  let error = $state('');
  let search = $state('');
  let cropFilter = $state('all');
  let statusFilter = $state('all');
  let successMessage = $state('');

  let copy = $derived(pt($currentLanguage));

  let labels = $derived.by(() => {
    const totalAcres = decisions.reduce((acc, d) => acc + (d.area_acres || 0), 0);
    if ($currentLanguage === 'hi') {
      return {
        pageTitle: 'आपकी भूमि',
        subtitle: `${decisions.length} खेत · ${totalAcres.toFixed(1)} एकड़`,
        addField: 'खेत जोड़ें',
        removedNotice: 'खेत आपके फार्म से हटा दिया गया।',
        close: 'बंद करें',
        searchPlaceholder: 'खेत, फसल या गांव के नाम से खोजें...',
        searchAria: 'खेत खोजें',
        allPill: `सभी (${decisions.length})`,
        needsWaterPill: 'पानी चाहिए',
        needsCheckPill: 'जाँच जरूरी',
        healthyPill: 'स्वस्थ',
        noFieldsTitle: 'अभी कोई खेत नहीं जुड़ा है',
        noMatchesTitle: 'कोई मेल खाने वाला खेत नहीं मिला',
        noFieldsBody: 'मिट्टी की नमी ट्रैक करने के लिए फसल और स्थान के साथ पहला खेत जोड़ें।',
        noMatchesBody: 'खोज शब्द या फ़िल्टर हटाकर फिर देखें।',
        addFirstField: 'पहला खेत जोड़ें',
        askPrompt: 'आज मेरे किस खेत पर ध्यान देने की जरूरत है?'
      };
    }
    if ($currentLanguage === 'kn') {
      return {
        pageTitle: 'ನಿಮ್ಮ ಭೂಮಿ',
        subtitle: `${decisions.length} ಹೊಲಗಳು · ${totalAcres.toFixed(1)} ಎಕರೆ`,
        addField: 'ಹೊಲ ಸೇರಿಸಿ',
        removedNotice: 'ಹೊಲವನ್ನು ನಿಮ್ಮ ಫಾರ್ಮ್‌ನಿಂದ ತೆಗೆದುಹಾಕಲಾಗಿದೆ.',
        close: 'ಮುಚ್ಚಿ',
        searchPlaceholder: 'ಹೊಲ, ಬೆಳೆ ಅಥವಾ ಊರಿನ ಹೆಸರಿನಿಂದ ಹುಡುಕಿ...',
        searchAria: 'ಹೊಲಗಳನ್ನು ಹುಡುಕಿ',
        allPill: `ಎಲ್ಲಾ (${decisions.length})`,
        needsWaterPill: 'ನೀರು ಬೇಕು',
        needsCheckPill: 'ತಪಾಸಣೆ ಬೇಕು',
        healthyPill: 'ಸರಿಯಾಗಿದೆ',
        noFieldsTitle: 'ಇನ್ನೂ ಯಾವುದೇ ಹೊಲ ಸೇರಿಸಿಲ್ಲ',
        noMatchesTitle: 'ಹೊಂದಿಕೆಯಾಗುವ ಹೊಲಗಳು ಕಂಡುಬಂದಿಲ್ಲ',
        noFieldsBody: 'ಮಣ್ಣಿನ ತೇವಾಂಶ ಗಮನಿಸಲು ಬೆಳೆ ಮತ್ತು ಸ್ಥಳದೊಂದಿಗೆ ನಿಮ್ಮ ಮೊದಲ ಹೊಲವನ್ನು ಸೇರಿಸಿ.',
        noMatchesBody: 'ಹುಡುಕಾಟ ಅಥವಾ ಫಿಲ್ಟರ್ ತೆಗೆದು ಮತ್ತೆ ಪ್ರಯತ್ನಿಸಿ.',
        addFirstField: 'ಮೊದಲ ಹೊಲ ಸೇರಿಸಿ',
        askPrompt: 'ಇಂದು ನನ್ನ ಯಾವ ಹೊಲಕ್ಕೆ ಹೆಚ್ಚಿನ ಗಮನ ಬೇಕು?'
      };
    }
    return {
      pageTitle: 'Your land',
      subtitle: `${decisions.length} ${decisions.length === 1 ? 'field' : 'fields'} · ${totalAcres.toFixed(1)} acres`,
      addField: 'Add field',
      removedNotice: 'Field removed from your farm.',
      close: 'Close',
      searchPlaceholder: 'Search field, crop, or village...',
      searchAria: 'Search fields',
      allPill: `All (${decisions.length})`,
      needsWaterPill: 'Needs water',
      needsCheckPill: 'Needs check',
      healthyPill: 'Healthy',
      noFieldsTitle: 'No fields added yet',
      noMatchesTitle: 'No matching fields',
      noFieldsBody: 'Add a field with its crop and location to start tracking soil water.',
      noMatchesBody: 'Try clearing your search or filter.',
      addFirstField: 'Add your first field',
      askPrompt: 'Which of my fields needs attention today?'
    };
  });

  async function loadFields() {
    loading = true;
    error = '';
    try {
      const overview = await api.get<FarmDecisionOverview>('/api/v1/decision/farm');
      decisions = overview?.decisions || [];
    } catch (err: any) {
      error = err instanceof ApiError ? err.message : copy.errorNetworkRetry;
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    if (typeof window !== 'undefined' && new URLSearchParams(window.location.search).get('deleted') === '1') {
      successMessage = labels.removedNotice;
    }
    loadFields();
  });

  let crops = $derived(Array.from(new Set(decisions.map((d) => d.crop_type).filter(Boolean))));

  let filtered = $derived(
    decisions.filter((d) => {
      const q = search.trim().toLowerCase();
      const matchesQuery =
        !q ||
        d.field_name.toLowerCase().includes(q) ||
        d.crop_type.toLowerCase().includes(q) ||
        (d.location || '').toLowerCase().includes(q);
      const matchesCrop = cropFilter === 'all' || d.crop_type === cropFilter;
      const code = resolveStatusCode(d);
      const matchesStatus =
        statusFilter === 'all' ||
        (statusFilter === 'needs_water' && (code === 'irrigation_recommended' || code === 'check_before_watering')) ||
        (statusFilter === 'needs_check' && (code === 'measurement_needed' || code === 'sensor_needs_attention')) ||
        (statusFilter === 'healthy' && (code === 'no_watering_needed' || code === 'possible_excess_moisture'));
      return matchesQuery && matchesCrop && matchesStatus;
    })
  );

  function selectAllFilters() {
    statusFilter = 'all';
    cropFilter = 'all';
  }
</script>

<svelte:head>
  <title>{copy.navFields} - Verdant</title>
</svelte:head>

<div class="space-y-5 v-settle" data-loaded={String(!loading)}>
  <div class="flex flex-wrap items-end justify-between gap-4 pb-4 border-b border-[var(--border-hairline)]">
    <div>
      <h1 class="font-editorial text-[28px] sm:text-[32px] font-medium tracking-[-0.02em] text-[var(--text-primary)] leading-tight">
        {labels.pageTitle}
      </h1>
      <p class="text-[14px] text-[var(--text-secondary)] mt-1 tabular-nums">
        {labels.subtitle}
      </p>
    </div>

    <div class="flex items-center gap-2">
      <a href="/fields/new" class="v-btn-primary v-press min-h-[44px] px-4 text-[14px]">
        <Icon name="plus" size={16} />
        <span>{labels.addField}</span>
      </a>
    </div>
  </div>

  {#if successMessage}
    <div class="rounded-lg border border-[color-mix(in_srgb,var(--status-ok-text)_30%,transparent)] bg-[var(--status-ok-bg)] px-4 py-3 text-[14px] text-[var(--status-ok-text)] flex items-center justify-between">
      <span>{successMessage}</span>
      <button type="button" onclick={() => (successMessage = '')} class="text-[13px] underline cursor-pointer">{labels.close}</button>
    </div>
  {/if}

  {#if error}
    <div role="alert" class="rounded-lg border border-[color-mix(in_srgb,var(--status-danger-text)_30%,transparent)] bg-[var(--status-danger-bg)] p-4 text-[14px] text-[var(--status-danger-text)] flex items-center justify-between gap-2">
      <span>{error}</span>
      <button type="button" onclick={loadFields} class="v-btn-secondary v-press min-h-[42px] px-3.5 text-[13.5px]">{copy.retryLabel}</button>
    </div>
  {/if}

  <!-- Search + Scrollable Filter Pills -->
  <div class="space-y-3">
    <div class="relative">
      <Icon name="search" size={17} class="absolute left-3.5 top-1/2 -translate-y-1/2 text-[var(--text-muted)]" />
      <input
        type="search"
        bind:value={search}
        placeholder={labels.searchPlaceholder}
        class="v-input pl-10 min-h-[46px]"
        aria-label={labels.searchAria}
      />
    </div>

    <div class="flex items-center gap-2 overflow-x-auto pb-1 no-scrollbar" role="group" aria-label={labels.pageTitle}>
      <button
        type="button"
        onclick={selectAllFilters}
        class="v-press shrink-0 min-h-[40px] px-3.5 rounded-full border text-[13.5px] font-medium cursor-pointer transition-colors {statusFilter === 'all' && cropFilter === 'all'
          ? 'bg-[var(--accent)] text-[var(--accent-fg)] border-[var(--accent)]'
          : 'bg-[var(--bg-card)] text-[var(--text-secondary)] border-[var(--border-hairline)] hover:border-[var(--border-strong)]'}"
      >
        {labels.allPill}
      </button>

      <button
        type="button"
        onclick={() => {
          statusFilter = statusFilter === 'needs_water' ? 'all' : 'needs_water';
        }}
        class="v-press shrink-0 min-h-[40px] px-3.5 rounded-full border text-[13.5px] font-medium cursor-pointer transition-colors {statusFilter === 'needs_water'
          ? 'bg-[var(--accent)] text-[var(--accent-fg)] border-[var(--accent)]'
          : 'bg-[var(--bg-card)] text-[var(--text-secondary)] border-[var(--border-hairline)] hover:border-[var(--border-strong)]'}"
      >
        {labels.needsWaterPill}
      </button>

      <button
        type="button"
        onclick={() => {
          statusFilter = statusFilter === 'needs_check' ? 'all' : 'needs_check';
        }}
        class="v-press shrink-0 min-h-[40px] px-3.5 rounded-full border text-[13.5px] font-medium cursor-pointer transition-colors {statusFilter === 'needs_check'
          ? 'bg-[var(--accent)] text-[var(--accent-fg)] border-[var(--accent)]'
          : 'bg-[var(--bg-card)] text-[var(--text-secondary)] border-[var(--border-hairline)] hover:border-[var(--border-strong)]'}"
      >
        {labels.needsCheckPill}
      </button>

      <button
        type="button"
        onclick={() => {
          statusFilter = statusFilter === 'healthy' ? 'all' : 'healthy';
        }}
        class="v-press shrink-0 min-h-[40px] px-3.5 rounded-full border text-[13.5px] font-medium cursor-pointer transition-colors {statusFilter === 'healthy'
          ? 'bg-[var(--accent)] text-[var(--accent-fg)] border-[var(--accent)]'
          : 'bg-[var(--bg-card)] text-[var(--text-secondary)] border-[var(--border-hairline)] hover:border-[var(--border-strong)]'}"
      >
        {labels.healthyPill}
      </button>

      {#each crops as c}
        <button
          type="button"
          onclick={() => {
            cropFilter = cropFilter === c ? 'all' : c;
          }}
          class="v-press shrink-0 min-h-[40px] px-3.5 rounded-full border text-[13.5px] font-medium cursor-pointer transition-colors {cropFilter === c
            ? 'bg-[var(--accent)] text-[var(--accent-fg)] border-[var(--accent)]'
            : 'bg-[var(--bg-card)] text-[var(--text-secondary)] border-[var(--border-hairline)] hover:border-[var(--border-strong)]'}"
        >
          {c}
        </button>
      {/each}
    </div>
  </div>

  {#if loading}
    <div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
      {#each [1, 2, 3, 4] as _}
        <div class="v-card h-52 bg-[var(--bg-raised)]"></div>
      {/each}
    </div>
  {:else if filtered.length === 0}
    <div class="v-card py-12 px-6 text-center space-y-3">
      <p class="text-[15px] font-medium text-[var(--text-primary)]">
        {decisions.length === 0 ? labels.noFieldsTitle : labels.noMatchesTitle}
      </p>
      <p class="text-[13.5px] text-[var(--text-secondary)]">
        {decisions.length === 0 ? labels.noFieldsBody : labels.noMatchesBody}
      </p>
      {#if decisions.length === 0}
        <a href="/fields/new" class="v-btn-primary min-h-[44px] px-4 text-[13.5px]">{labels.addFirstField}</a>
      {/if}
    </div>
  {:else}
    <div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
      {#each filtered as decision (decision.field_id)}
        <FieldOverviewCard {decision} />
      {/each}
    </div>
  {/if}
</div>
